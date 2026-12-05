package main

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/eta"
	"github.com/tamachi-go/kandogo/internal/heater"
	"github.com/tamachi-go/kandogo/internal/preset"
	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/screen"
	"github.com/tamachi-go/kandogo/internal/telemetry"
	"github.com/tamachi-go/kandogo/internal/timeprop"
	"github.com/tamachi-go/kandogo/internal/ui"
)

// app 入出力の機器と、操作画面・安全判定・ヒーター制御をつなぐ
type app struct {
	gate    gate
	led     light
	sounds  soundPlayer
	encoder *encoder
	button  *button
	display *display
	probes  *probes
	driver  *heater.Driver
	// presets 毎ループ作り直さないよう一度だけ作る（ui.Machine の中と同じ並びなので SelectedIndex がそのまま使える）
	presets []preset.Preset
	panel   *ui.Machine
	monitor safety.Monitor
	// estimator 加熱中の酒温から目標に届くまでの残り時間を見積もる
	//
	// 止めても記録は消さない（同じ目標で短く止めて加熱し直したときは続きから見積もり、古い記録は eta.Estimator が捨てる）
	estimator eta.Estimator
	// duty 前のループからこのループまでゲートを動かしていた出力率（safety に渡す）
	duty timeprop.Permille
	// start 起動した時刻（記録の経過時間の起点）
	start time.Time
}

// newApp OFF にしてある g と、ほかの機器を用意した app を返す
func newApp(g gate) *app {
	driver, err := heater.New(heaterPeriod)
	if err != nil {
		halt("heater", err)
	}
	b := newButton(buttonPin, time.Now())
	return &app{
		gate:    g,
		led:     newLight(machine.PWM0, ledPin),
		sounds:  startSoundPlayer(newBuzzer(machine.PWM6, buzzerPin)),
		encoder: newEncoder(encoderPinA, encoderPinB),
		button:  b,
		display: newDisplay(machine.I2C1, sdaPin, sclPin),
		probes:  newProbes(oneWirePin),
		driver:  driver,
		presets: preset.All(),
		panel:   ui.New(b.Active()),
		duty:    timeprop.Off,
		start:   time.Now(),
	}
}

// notifyRestart 前回の運転がウォッチドッグのリセットで途切れたことを、停止の画面と異常音で知らせる
func (a *app) notifyRestart() {
	perform(a.panel.Stop(ui.Fault{Watchdog: true}, a.button.Active()), false, a.sounds, a.led)
}

// step 時刻 now のメインループ 1 周分
//
// 安全のため、次の順番を崩さない
//  1. 操作（ClearFault）→ monitor.Reset を monitor.Update より前に呼ぶ
//     後に呼ぶと、このループの判定（止める理由）を Reset で消してしまい、異常のまま加熱を許す判定をヒーターに渡し得る
//  2. monitor.Update → react（Stop で状態を Stopped にする）→ 状態を読み直してから driver.Update
//     react より前に読んだ状態を使うと、止めたループで加熱中のままヒーターを決めることになる
//  3. driver には同じループの status を渡す（前のループの判定だと、止めた直後の 1 周だけゲートが ON に残り得る）
func (a *app) step(now time.Time) {
	rotate(a.panel, a.encoder.Take())

	// ui の前提（Update → Button → Tick）に従う
	var action ui.Action
	if change, ok := a.button.Update(now); ok {
		action |= a.panel.Button(change)
	}
	action |= a.panel.Tick(now)
	// 確かめたら、このループの判定から最初からやり直す（順番 1: Update より前に呼ぶ）
	if action.Has(ui.ClearFault) {
		a.monitor.Reset()
		println("fault cleared")
	}
	// 延長できるかは前のループの判定（保温中か・止めていないか）で決まる
	extended := action.Has(ui.ExtendHolding) && a.monitor.ExtendHolding()
	if extended {
		println("holding extended")
	}

	measured := a.probes.Poll(now)
	status := a.monitor.Update(safety.Input{
		Now:      now,
		Phase:    a.panel.State().Phase(),
		Duty:     a.duty,
		Measured: measured,
		Water:    a.probes.Water(),
		Sake:     a.probes.Sake(),
	})
	// 順番 2: 止める理由があればここで Stopped にする
	action |= react(a.panel, status, measured, a.button.Active(), now)

	// ヒーターは Action のエッジではなく、このループの状態と判定から毎回決める（止めたループですぐ Low になる）
	// 順番 2・3: react のあとの状態を読み直し、同じループの status を渡す
	out := a.driver.Update(heater.Input{
		Now:      now,
		Running:  a.panel.State().Phase() != safety.Idle,
		Status:   status,
		Measured: measured,
		Target:   a.panel.Selected().Target,
	})
	a.gate.Set(out.On)
	a.duty = out.Duty
	if measured {
		a.record(now, out, status)
		a.estimate(now, status)
	}

	perform(action, extended, a.sounds, a.led)
	if a.display.Due(now) {
		a.display.Show(now, screen.Render(view(a.panel, a.presets, status, &a.estimator, now)))
	}
}

// estimate 測り終えた回の酒温・水温 status を、加熱中なら残り時間の見積もりに渡す（読めなかった温度は渡さない）
func (a *app) estimate(now time.Time, status safety.Status) {
	if a.panel.State() != ui.Heating || !status.Sake.Valid || !status.Water.Valid {
		return
	}
	a.estimator.Add(now, a.panel.Selected().Target, status.Sake.Temp, status.Water.Temp)
}

// record 測り終えた回の状態を、制御の調整のために CSV の 1 行でシリアルに出す（列は telemetry.Header）
//
// println は USB CDC（machine.Serial）に書き、送信バッファ（TinyGo 0.44 で 512 バイト）に空きができるまで戻らない
// ホストの DTR も RTS も立っていないとき（ポートを開いていない）は書かずに捨てるので止まらないが、
// 立ったままホストが読まないとき（ポートを開いたまま読まない、など）はバッファが埋まった時点でメインループが止まる
// 開いたままケーブルを抜いても同じになる（今の基板のように 24V 側から 5V を給電し、USB を抜いても動き続けるとき）
// そうなるとゲートは最後の状態のまま残り、watchdogTimeout（3 秒）でチップごとリセットされる
// cmd/kandogo のほかの println（control.go・probes.go など）も同じ
func (a *app) record(now time.Time, out heater.Output, status safety.Status) {
	setpoint, aiming := a.driver.WaterSetpoint()
	println(telemetry.Record{
		Uptime:        now.Sub(a.start),
		State:         a.panel.State(),
		Target:        a.panel.Selected().Target,
		Water:         a.probes.Water(),
		Sake:          a.probes.Sake(),
		WaterSetpoint: setpoint,
		Aiming:        aiming,
		Duty:          out.Duty,
		On:            out.On,
		Stop:          status.Reason,
	}.Line())
}
