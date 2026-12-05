// Buzzer 圧電ブザーで操作音・目標到達・異常停止の想定のビープと、周波数を変えた音を順に繰り返し鳴らす
//
// どのパターンか（周波数を変えるときは周波数も）をシリアルに出す
// 配線は D2 → ブザー → GND（PKM13EPYH4000-A0 は向きなし）
package main

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/beep"
)

const (
	// buzzerPin 圧電ブザーの片側（ボード定義で GPIO28、PWM6 のチャンネル A）
	buzzerPin = machine.D2
	// resonantFrequency PKM13EPYH4000-A0 の共振周波数（Hz）で、いちばん大きく鳴る
	resonantFrequency = 4000
	// dutyDivisor Top をこれで割った値を Set してデューティ 50% にする（圧電ブザーは方形波で最も大きく鳴る）
	dutyDivisor = 2

	// shortBeep / shortGap / reachedCount / alarmBeep 本体の音を確かめるので、cmd/kandogo の sound.go と同じ値にする
	shortBeep    = 100 * time.Millisecond
	shortGap     = 100 * time.Millisecond
	reachedCount = 3
	alarmBeep    = time.Second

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

// pwmGroup machine の PWM スライスのうち、ここで使う操作
type pwmGroup interface {
	SetPeriod(period uint64) error
	Top() uint32
	Set(channel uint8, value uint32)
}

// buzzer PWM の1チャンネルにつないだ圧電ブザー
//
// 止めるときは duty 0 で Low に保つ（浮かせたり High に張り付けたりしない）
type buzzer struct {
	pwm     pwmGroup
	channel uint8
}

// Start デューティ 50% で鳴らす
//
// 周期を変えると Top も変わるので、鳴らすたびに読み直す
func (b buzzer) Start() {
	b.pwm.Set(b.channel, b.pwm.Top()/dutyDivisor)
}

// Stop duty 0 にして無音にする
func (b buzzer) Stop() {
	b.pwm.Set(b.channel, 0)
}

// tune 鳴らす周波数を Hz で変える
//
// 鳴らしていないときに呼ぶ（鳴らしながら周期を変えると 1 周期ぶん波形が乱れるため）
// 失敗するのは周期が PWM で出せないときだけなので、ブザーを止めて誤りを出して止まる
func (b buzzer) tune(hz uint64) {
	if err := b.pwm.SetPeriod(periodOf(hz)); err != nil {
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
	// 失敗するのはピンや周期の指定が不正なときだけで、再試行しても直らない
	if err := pwm.Configure(machine.PWMConfig{Period: periodOf(resonantFrequency)}); err != nil {
		halt(err)
	}
	channel, err := pwm.Channel(buzzerPin)
	if err != nil {
		halt(err)
	}
	b := buzzer{pwm: pwm, channel: channel}
	b.Stop()

	click := beep.Pattern{{On: shortBeep}}
	reached := beep.Repeat(beep.Tone{On: shortBeep, Off: shortGap}, reachedCount)
	alarm := beep.Pattern{{On: alarmBeep}}

	for {
		println("pattern: click (short x1)")
		beep.Play(click, b, time.Sleep)
		time.Sleep(patternInterval)

		println("pattern: reached, short beeps:", reachedCount)
		beep.Play(reached, b, time.Sleep)
		time.Sleep(patternInterval)

		println("pattern: alarm (long x1)")
		beep.Play(alarm, b, time.Sleep)
		time.Sleep(patternInterval)

		println("pattern: sweep", sweepLow, "-", sweepHigh, "Hz")
		playSweep(b)
		time.Sleep(patternInterval)
	}
}

// playSweep sweepLow から sweepHigh まで sweepStep ずつ周波数を変えて鳴らし、最後に共振周波数へ戻す
func playSweep(b buzzer) {
	tone := beep.Pattern{{On: sweepBeep, Off: sweepGap}}
	for hz := uint64(sweepLow); hz <= sweepHigh; hz += sweepStep {
		b.tune(hz)
		println("sweep:", hz, "Hz")
		beep.Play(tone, b, time.Sleep)
	}
	b.tune(resonantFrequency)
}

// halt シリアルモニタを後から開いても見えるよう、設定の誤りを出し続けて止まる
//
// 鳴りっぱなしにならないよう、呼ぶ前にブザーを止めておくこと
func halt(err error) {
	for {
		println("pwm config error (fix buzzerPin / frequencies in the code, not the wiring):", err.Error())
		time.Sleep(haltReportInterval)
	}
}
