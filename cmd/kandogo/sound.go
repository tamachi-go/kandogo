package main

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/beep"
)

const (
	// resonantFrequency PKM13EPYH4000-A0 の共振周波数（Hz）で、いちばん大きく鳴る
	resonantFrequency = 4000
	// buzzerPeriod ブザーの PWM の周期（ns）
	buzzerPeriod = uint64(time.Second / resonantFrequency)
	// dutyDivisor Top をこれで割った値を Set してデューティ 50% にする（圧電ブザーは方形波で最も大きく鳴る）
	dutyDivisor = 2

	shortBeep    = 100 * time.Millisecond
	shortGap     = 100 * time.Millisecond
	reachedCount = 3
	// alarmBeep 異常で止めたときに鳴らす長さ（ほかの音と聞き分けられるよう 1 回を長くする）
	alarmBeep = time.Second
	// warningBeep / warningGap / warningCount 保温の残りが少ないときの音（到達音より長めの 2 回）
	warningBeep  = 300 * time.Millisecond
	warningGap   = 200 * time.Millisecond
	warningCount = 2
	// soundQueueSize 鳴らしている途中に待たせておけるパターンの数（あふれた分は鳴らさない）
	soundQueueSize = 1
)

// buzzer PWM の1チャンネルにつないだ圧電ブザー
//
// 止めるときは duty 0 で Low に保つ（浮かせたり High に張り付けたりしない）
type buzzer struct {
	pwm     pwmGroup
	channel uint8
}

// newBuzzer pwm のスライスで pin のブザーを、止めた状態で返す
func newBuzzer(pwm pwmGroup, pin machine.Pin) buzzer {
	if err := pwm.Configure(machine.PWMConfig{Period: buzzerPeriod}); err != nil {
		halt("buzzer pwm", err)
	}
	channel, err := pwm.Channel(pin)
	if err != nil {
		halt("buzzer pwm", err)
	}
	b := buzzer{pwm: pwm, channel: channel}
	b.Stop()
	return b
}

// Start デューティ 50% で鳴らす
func (b buzzer) Start() {
	b.pwm.Set(b.channel, b.pwm.Top()/dutyDivisor)
}

// Stop duty 0 にして無音にする
func (b buzzer) Stop() {
	b.pwm.Set(b.channel, 0)
}

// soundPlayer メインループを止めずにブザーを鳴らす
//
// beep.Play は鳴り終わるまでブロックするので、専用の goroutine に鳴らしてもらう
type soundPlayer struct {
	queue   chan<- beep.Pattern
	click   beep.Pattern
	reached beep.Pattern
	alarm   beep.Pattern
	warning beep.Pattern
}

// startSoundPlayer b を鳴らす goroutine を起動して soundPlayer を返す
func startSoundPlayer(b buzzer) soundPlayer {
	queue := make(chan beep.Pattern, soundQueueSize)
	go func() {
		for p := range queue {
			beep.Play(p, b, time.Sleep)
		}
	}()
	return soundPlayer{
		queue:   queue,
		click:   beep.Pattern{{On: shortBeep}},
		reached: beep.Repeat(beep.Tone{On: shortBeep, Off: shortGap}, reachedCount),
		alarm:   beep.Pattern{{On: alarmBeep}},
		warning: beep.Repeat(beep.Tone{On: warningBeep, Off: warningGap}, warningCount),
	}
}

// Alarm 異常で止めたことを知らせる音を鳴らす
func (s soundPlayer) Alarm() {
	s.play(s.alarm)
}

// Warning 保温の残り時間が少ないことを知らせる音を鳴らす
func (s soundPlayer) Warning() {
	s.play(s.warning)
}

// Click 決定・中止・確認・延長の操作音を鳴らす
func (s soundPlayer) Click() {
	s.play(s.click)
}

// Reached 目標到達の音を鳴らす
func (s soundPlayer) Reached() {
	s.play(s.reached)
}

// play p を鳴らす順番に並べる（待ちがいっぱいなら捨てて、メインループを待たせない）
func (s soundPlayer) play(p beep.Pattern) {
	select {
	case s.queue <- p:
	default:
		println("sound dropped: still playing")
	}
}
