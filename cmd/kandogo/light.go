package main

import (
	"machine"
	"time"
)

const (
	// ledFrequency 点滅して見えない程度に高くする（Hz）
	ledFrequency = 1000
	// ledPeriod LED の PWM の周期（ns）
	ledPeriod = uint64(time.Second / ledFrequency)
	// ledBrightnessPercent 点灯するときの明るさ（デューティ、%）
	//
	// 330Ω 直列で全灯だと眩しいので下げている（実機を見て調整する）
	ledBrightnessPercent = 30
	percent              = 100
)

// pwmGroup machine の PWM スライスのうち、ここで使う操作
type pwmGroup interface {
	Configure(config machine.PWMConfig) error
	Channel(pin machine.Pin) (uint8, error)
	Top() uint32
	Set(channel uint8, value uint32)
}

// light 目標到達を知らせるエンコーダー内蔵の LED（notify.Light）
type light struct {
	pwm     pwmGroup
	channel uint8
}

// newLight pwm のスライスで pin の LED を消灯した状態で返す
func newLight(pwm pwmGroup, pin machine.Pin) light {
	if err := pwm.Configure(machine.PWMConfig{Period: ledPeriod}); err != nil {
		halt("led pwm", err)
	}
	channel, err := pwm.Channel(pin)
	if err != nil {
		halt("led pwm", err)
	}
	l := light{pwm: pwm, channel: channel}
	l.Off()
	return l
}

// On ledBrightnessPercent の明るさで点ける
func (l light) On() {
	l.pwm.Set(l.channel, l.pwm.Top()*ledBrightnessPercent/percent)
}

// Off 消す
func (l light) Off() {
	l.pwm.Set(l.channel, 0)
}
