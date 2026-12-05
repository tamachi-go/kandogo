package board

import (
	"device/rp"
	"machine"
	"time"
)

// WatchdogTimeout StartWatchdog のあと、この時間 machine.Watchdog.Update が呼ばれなかったらチップごとリセットする
//
// 止まったときにゲートが ON のまま残るのはこの時間までで、約 38W × 3 秒（約 115J）は湯 500ml を約 0.05℃ 上げる程度
// リセットで GPIO も初期化され、ゲートは 10kΩ のプルダウンで OFF になり、起動後は NewGate で Low から始める
// cmd/kandogo のメインループの 1 周は長くても約 50ms（OLED の 1 フレーム転送 約 25ms と DS18B20 ×2 の読み取り）で、
// OLED や I2C の不調で 1 回の転送が TinyGo の I2C のタイムアウト（最大 500ms）まで延びても届かない長さにする
// cmd/heatercheck のループの 1 周は 10ms の待ちと切り替わりの 1 行の println だけで、届くのはシリアルで詰まったときだけ
const WatchdogTimeout = 3 * time.Second

const (
	// watchdogTimeoutMillis machine.WatchdogConfig に渡す WatchdogTimeout（ms）
	watchdogTimeoutMillis = uint32(WatchdogTimeout / time.Millisecond)
	// watchdogMagic ウォッチドッグを動かしている印として SCRATCH4 に書く値
	//
	// pico-sdk の watchdog_enable_caused_reboot と同じ値と考え方で、書き込み後の再起動（ブートローダーが SCRATCH4 を書き換える）を
	// このプログラムのウォッチドッグによるリセットと取り違えないようにする
	watchdogMagic = 0x6ab73121
)

// ResetByWatchdog 直前のリセットがこのプログラムのウォッチドッグのタイムアウトによるものかを返す
//
// StartWatchdog より前に呼ぶ（呼んだあとは印を書き直すため）
// R ボタンや電源の入れ直しでは REASON が消えるので false になる
func ResetByWatchdog() bool {
	return rp.WATCHDOG.REASON.HasBits(rp.WATCHDOG_REASON_TIMER) && rp.WATCHDOG.SCRATCH4.Get() == watchdogMagic
}

// StartWatchdog WatchdogTimeout でウォッチドッグを動かし始める
//
// 以後は止まり続けるループでも毎回 machine.Watchdog.Update を呼ぶこと（呼ばずに止まり続けるとリセットされる）
// リセットのあとのウォッチドッグの状態に頼らないよう、リセットのあとも呼んで設定し直す
// 設定し直さないと Update が LOAD に 0 を書くだけになり、ENABLE が残っていればすぐリセットを繰り返す
// 失敗したら *ConfigError を返す
func StartWatchdog() error {
	rp.WATCHDOG.SCRATCH4.Set(watchdogMagic)
	if err := machine.Watchdog.Configure(machine.WatchdogConfig{TimeoutMillis: watchdogTimeoutMillis}); err != nil {
		return &ConfigError{Op: "watchdog configure", Err: err}
	}
	if err := machine.Watchdog.Start(); err != nil {
		return &ConfigError{Op: "watchdog start", Err: err}
	}
	return nil
}
