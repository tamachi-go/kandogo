package main

import (
	"device/rp"
	"machine"
	"time"
)

// cmd/kandogo の watchdog.go と同じ仕組みと値にする（cmd 間で共有するパッケージはまだないので写している）
const (
	// watchdogTimeout run のループがこの時間 Update しなかったらチップごとリセットする
	//
	// run の 1 周は pollInterval（10ms）と切り替わりの 1 行の println だけで、届くのはシリアルで詰まったときだけ
	// 止まったときに D0 が High のまま残るのはこの時間までで、リセットで GPIO も初期化され、ゲートは 10kΩ のプルダウンで OFF になる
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
// R ボタンや電源の入れ直しでは REASON が消えるので false になる
func resetByWatchdog() bool {
	return rp.WATCHDOG.REASON.HasBits(rp.WATCHDOG_REASON_TIMER) && rp.WATCHDOG.SCRATCH4.Get() == watchdogMagic
}

// startWatchdog watchdogTimeout でウォッチドッグを動かし始める
//
// 以後は止まり続けるループでも毎回 machine.Watchdog.Update を呼ぶこと
func startWatchdog(g gate) {
	rp.WATCHDOG.SCRATCH4.Set(watchdogMagic)
	if err := machine.Watchdog.Configure(machine.WatchdogConfig{TimeoutMillis: watchdogTimeoutMillis}); err != nil {
		halt(g, "watchdog", err)
	}
	if err := machine.Watchdog.Start(); err != nil {
		halt(g, "watchdog", err)
	}
}
