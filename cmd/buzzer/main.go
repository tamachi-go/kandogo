// Buzzer 圧電ブザーで操作音・目標到達・異常停止の想定のビープと、周波数を変えた音を順に繰り返し鳴らす
//
// どのパターンか（周波数を変えるときは周波数も）をシリアルに出す
// 配線は D2 → ブザー → GND（PKM13EPYH4000-A0 は向きなし）
package main

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/beep"
	"github.com/tamachi-go/kandogo/internal/board"
	"github.com/tamachi-go/kandogo/internal/chime"
)

const (
	// sweepLow / sweepHigh / sweepStep 鳴らし比べる周波数の範囲と刻み（Hz）
	sweepLow  = 2000
	sweepHigh = 5000
	sweepStep = 250
	// sweepBeep / sweepGap 1つの周波数を鳴らす時間と、次の周波数までの間
	sweepBeep = 500 * time.Millisecond
	sweepGap  = 300 * time.Millisecond

	// patternInterval パターンとパターンの間の無音の時間
	patternInterval = 3 * time.Second

	// haltReportInterval 止まったあとに設定の誤りを出し直す間隔
	haltReportInterval = 2 * time.Second
)

// periodSetter machine の PWM スライスのうち、周期を変える操作
type periodSetter interface {
	SetPeriod(period uint64) error
}

// tune b を鳴らす pwm の周波数を Hz で変える
//
// 鳴らしていないときに呼ぶ（鳴らしながら周期を変えると 1 周期ぶん波形が乱れるため）
// b は鳴らすたびに Top を読み直すので、周期を変えてもデューティ 50% のまま鳴る
// 失敗するのは周期が PWM で出せないときだけなので、ブザーを止めて誤りを出して止まる
func tune(pwm periodSetter, b board.Buzzer, hz uint64) {
	if err := pwm.SetPeriod(periodOf(hz)); err != nil {
		b.Stop()
		halt(err)
	}
}

// periodOf 周波数 hz の PWM の周期（ns）
func periodOf(hz uint64) uint64 {
	return uint64(time.Second) / hz
}

func main() {
	pwm := machine.PWM6
	b, err := board.NewBuzzer(pwm, board.BuzzerPin)
	if err != nil {
		halt(err)
	}

	// 本体の音を確かめるので、本体と同じ internal/chime の音を鳴らす
	click := chime.Click()
	reached := chime.Reached()
	alarm := chime.Alarm()

	for {
		println("pattern: click (short x1)")
		beep.Play(click, b, time.Sleep)
		time.Sleep(patternInterval)

		println("pattern: reached, short beeps:", len(reached))
		beep.Play(reached, b, time.Sleep)
		time.Sleep(patternInterval)

		println("pattern: alarm (long x1)")
		beep.Play(alarm, b, time.Sleep)
		time.Sleep(patternInterval)

		println("pattern: sweep", sweepLow, "-", sweepHigh, "Hz")
		playSweep(pwm, b)
		time.Sleep(patternInterval)
	}
}

// playSweep sweepLow から sweepHigh まで sweepStep ずつ周波数を変えて鳴らし、最後に共振周波数へ戻す
func playSweep(pwm periodSetter, b board.Buzzer) {
	tone := beep.Pattern{{On: sweepBeep, Off: sweepGap}}
	for hz := uint64(sweepLow); hz <= sweepHigh; hz += sweepStep {
		tune(pwm, b, hz)
		println("sweep:", hz, "Hz")
		beep.Play(tone, b, time.Sleep)
	}
	tune(pwm, b, board.BuzzerFrequency)
}

// halt シリアルモニタを後から開いても見えるよう、設定の誤りを出し続けて止まる
//
// 鳴りっぱなしにならないよう、呼ぶ前にブザーを止めておくこと
func halt(err error) {
	for {
		println("pwm config error (fix board.BuzzerPin / the frequencies in the code, not the wiring):", err.Error())
		time.Sleep(haltReportInterval)
	}
}
