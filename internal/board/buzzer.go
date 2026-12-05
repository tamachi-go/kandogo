package board

import (
	"machine"
	"time"
)

const (
	// BuzzerFrequency PKM13EPYH4000-A0 の共振周波数（Hz）で、いちばん大きく鳴る
	BuzzerFrequency = 4000
	// buzzerPeriod BuzzerFrequency の PWM の周期（ns）
	buzzerPeriod = uint64(time.Second / BuzzerFrequency)
	// dutyDivisor Top をこれで割った値を Set してデューティ 50% にする（圧電ブザーは方形波で最も大きく鳴る）
	dutyDivisor = 2
)

// PWM machine の PWM スライス（machine.PWM0 など）のうち、ここと cmd で使う操作
type PWM interface {
	Configure(config machine.PWMConfig) error
	Channel(pin machine.Pin) (uint8, error)
	Top() uint32
	Set(channel uint8, value uint32)
}

// Buzzer PWM の 1 チャンネルにつないだ圧電ブザー（beep.Sounder）
//
// 止めるときは duty 0 で Low に保つ（浮かせたり High に張り付けたりしない）
type Buzzer struct {
	pwm     PWM
	channel uint8
}

// NewBuzzer pwm のスライスを BuzzerFrequency で設定し、pin のブザーを止めた状態で返す
//
// 失敗したら *ConfigError を返す
func NewBuzzer(pwm PWM, pin machine.Pin) (Buzzer, error) {
	if err := pwm.Configure(machine.PWMConfig{Period: buzzerPeriod}); err != nil {
		return Buzzer{}, &ConfigError{Op: "pwm configure", Err: err}
	}
	channel, err := pwm.Channel(pin)
	if err != nil {
		return Buzzer{}, &ConfigError{Op: "pwm channel", Err: err}
	}
	b := Buzzer{pwm: pwm, channel: channel}
	b.Stop()
	return b, nil
}

// Start デューティ 50% で鳴らす
//
// 周期を変えると Top も変わるので、鳴らすたびに読み直す
func (b Buzzer) Start() {
	b.pwm.Set(b.channel, b.pwm.Top()/dutyDivisor)
}

// Stop duty 0 にして無音にする
func (b Buzzer) Stop() {
	b.pwm.Set(b.channel, 0)
}
