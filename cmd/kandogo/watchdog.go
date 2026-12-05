package main

import (
	"device/rp"
	"machine"
	"time"
)

// cmd/heatercheck の watchdog.go にも写している（値を変えるときは両方）
const (
	// watchdogTimeout メインループがこの時間 Update しなかったらチップごとリセットする
	//
	// 普段のメインループの 1 周は長くても約 50ms（OLED の 1 フレーム転送 約 25ms と DS18B20 ×2 の読み取り）で、
	// OLED や I2C の不調で 1 回の転送が TinyGo の I2C のタイムアウト（最大 500ms）まで延びても届かない長さにする
	// 止まったときにヒーターが ON のまま残るのはこの時間までで、約 38W × 3 秒（約 115J）は湯 500ml を約 0.05℃ 上げる程度
	// リセットで GPIO も初期化され、ゲートは 10kΩ のプルダウンで OFF になり、起動後は newGate で Low から始める
	watchdogTimeout = 3 * time.Second
	// watchdogTimeoutMillis machine.WatchdogConfig に渡す watchdogTimeout（ms）
	watchdogTimeoutMillis = uint32(watchdogTimeout / time.Millisecond)
	// watchdogMagic ウォッチドッグを動かしている印として SCRATCH4 に書く値
	//
	// pico-sdk の watchdog_enable_caused_reboot と同じ値と考え方で、書き込み後の再起動（ブートローダーが SCRATCH4 を書き換える）を
	// このプログラムのウォッチドッグによるリセットと取り違えないようにする
	watchdogMagic = 0x6ab73121
)

// resetByWatchdog 直前のリセットがこのプログラムのウォッチドッグのタイムアウトによるものかを返す
//
// startWatchdog より前に呼ぶ（呼んだあとは印を書き直すため）
func resetByWatchdog() bool {
	return rp.WATCHDOG.REASON.HasBits(rp.WATCHDOG_REASON_TIMER) && rp.WATCHDOG.SCRATCH4.Get() == watchdogMagic
}

// startWatchdog watchdogTimeout でウォッチドッグを動かし始める
//
// 以後はメインループで毎回 machine.Watchdog.Update を呼ぶこと（halt のように止まり続けるとリセットされる）
func startWatchdog() {
	rp.WATCHDOG.SCRATCH4.Set(watchdogMagic)
	if err := machine.Watchdog.Configure(machine.WatchdogConfig{TimeoutMillis: watchdogTimeoutMillis}); err != nil {
		halt("watchdog", err)
	}
	if err := machine.Watchdog.Start(); err != nil {
		halt("watchdog", err)
	}
}
