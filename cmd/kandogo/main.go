// Kandogo 熱燗マシンの本体
//
// エンコーダーで燗のプリセットを選び、決定ボタンで加熱を始め、酒温が目標に届いたらブザーと LED で知らせて保温に移る
// 加熱中・保温中は決定ボタンの長押しで中止する
// ステップ3ではヒーターはまだ制御せず、常に OFF のまま画面と操作だけを動かす
package main

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/preset"
	"github.com/tamachi-go/kandogo/internal/quadrature"
	"github.com/tamachi-go/kandogo/internal/screen"
	"github.com/tamachi-go/kandogo/internal/ui"
)

// ピン割り当て（CLAUDE.md のピン表と同じ）
const (
	// heaterPin MOSFET のゲート（High でヒーター ON）
	heaterPin = machine.D0
	// oneWirePin DS18B20 ×2 のデータ線（4.7kΩで3.3Vにプルアップ済み）
	oneWirePin = machine.D1
	// buzzerPin 圧電ブザー（ボード定義で GPIO28、PWM6 のチャンネル A）
	buzzerPin = machine.D2
	// sdaPin / sclPin OLED の I2C1（ボード定義の I2C1_SDA_PIN / I2C1_SCL_PIN と同じ）
	sdaPin = machine.D4
	sclPin = machine.D5
	// ledPin エンコーダー LED のアノード側（ボード定義で GPIO0、PWM0 のチャンネル A）
	ledPin = machine.D6
	// encoderPinA / encoderPinB エンコーダーの A/B 相（C は GND、内蔵プルアップで読む）
	//
	// この並びで時計回りが Forward になる（cmd/encoder で確認済み）
	encoderPinA = machine.D8
	encoderPinB = machine.D9
	// buttonPin 決定ボタン（もう一方は GND、内蔵プルアップで読むので押すと Low）
	buttonPin = machine.D10
)

const (
	// loopInterval メインループの間隔
	//
	// ボタンの settleTime より十分短くする（OLED の転送や 1-Wire の読み取りがある回はその分延びる）
	loopInterval = time.Millisecond
	// haltReportInterval 止まったあとに設定の誤りを出し直す間隔
	haltReportInterval = 2 * time.Second
)

func main() {
	// 起動・リセット直後に何よりも先にヒーターを OFF にする
	heater := newHeater(heaterPin)

	led := newLight(machine.PWM0, ledPin)
	sounds := startSoundPlayer(newBuzzer(machine.PWM6, buzzerPin))
	encoder := newEncoder(encoderPinA, encoderPinB)
	button := newButton(buttonPin, time.Now())
	display := newDisplay(machine.I2C1, sdaPin, sclPin)
	probes := newProbes(oneWirePin)
	// 毎ループ作り直さないよう一度だけ作る（ui.Machine の中と同じ並びなので SelectedIndex がそのまま使える）
	presets := preset.All()

	panel := ui.New(button.Active())
	println("kandogo start")
	for {
		now := time.Now()
		rotate(panel, encoder.Take())

		// ui の前提（Update → Button → Tick）に従い、そのあとに酒温を渡す
		var action ui.Action
		if change, ok := button.Update(now); ok {
			action |= panel.Button(change)
		}
		action |= panel.Tick(now)
		if probes.Poll(now) && probes.Sake().Valid {
			action |= panel.UpdateSake(now, probes.Sake().Temp)
		}
		perform(action, sounds, led)

		// ステップ4でここから State() に応じてヒーター出力を決める（Action のエッジでは決めない）
		heater.Update(panel.State())

		if display.Due(now) {
			display.Show(now, screen.Render(view(panel, presets, probes, now)))
		}
		time.Sleep(loopInterval)
	}
}

// rotate エンコーダーから受け取った steps（向き付きのクリック数）だけ選択を動かす
func rotate(m *ui.Machine, steps int) {
	step := quadrature.Forward
	if steps < 0 {
		step = quadrature.Backward
		steps = -steps
	}
	for range steps {
		m.Rotate(step)
	}
}

// perform ui の Action のうち、ブザーと LED の演出を行う
//
// ヒーターはここでは触らない（State() から毎ループ決める）
func perform(action ui.Action, sounds soundPlayer, led light) {
	// 決定と到達が同じループで来る（決定した時点で酒温が目標以上）と、待ちに入れられるのは 1 つだけなので到達音が捨てられる
	// 到達のほうが知らせる意味が大きいので、そのときは到達音だけ鳴らす
	switch {
	case action.Has(ui.PlayReached):
		sounds.Reached()
	case action.Has(ui.StartHeating), action.Has(ui.StopHeating):
		sounds.Click()
	}
	// 点灯と消灯が同時に来ることはないが、来たら消灯を優先する
	switch {
	case action.Has(ui.LightOff):
		led.Off()
	case action.Has(ui.LightOn):
		led.On()
	}
}

// view 画面の組み立てに使う値を集める
func view(m *ui.Machine, presets []preset.Preset, p *probes, now time.Time) screen.View {
	return screen.View{
		State:    m.State(),
		Presets:  presets,
		Selected: m.SelectedIndex(),
		Sake:     p.Sake(),
		Water:    p.Water(),
		Elapsed:  now.Sub(m.ReachedAt()),
	}
}

// halt シリアルモニタを後から開いても見えるよう、設定の誤りを出し続けて止まる
//
// 失敗するのはピンや周波数の指定が不正なときだけで、再試行しても直らない
// ヒーターは main の最初に OFF にしてあり、ここでは触らない
func halt(what string, err error) {
	for {
		println(what, "config error (fix the constants in cmd/kandogo, not the wiring):", err.Error())
		time.Sleep(haltReportInterval)
	}
}
