// Encoderled ロータリーエンコーダー内蔵の赤 LED を点滅させたあと、PWM で明るさをゆっくり上げ下げする
//
// どの段階かをシリアルに出す
// 配線は D6 → 1kΩ → LED ⊕、LED ⊖ → GND のアクティブハイ
package main

import (
	"machine"
	"time"
)

const (
	// ledPin エンコーダー LED のアノード側（ボード定義で GPIO0、PWM0 のチャンネル A）
	ledPin = machine.D6
	// pwmFrequency 点滅して見えない程度に高くする（Hz）
	pwmFrequency = 1000
	pwmPeriod    = uint64(time.Second / pwmFrequency)

	blinkCount    = 5
	blinkInterval = 500 * time.Millisecond

	// fadeSteps 消灯から全灯までを何段階で変えるか
	fadeSteps uint32 = 100
	// fadeStepInterval 1段階ごとの間隔（片道 fadeSteps × fadeStepInterval = 2秒）
	fadeStepInterval = 20 * time.Millisecond

	// haltReportInterval 止まったあとに設定の誤りを出し直す間隔
	haltReportInterval = 2 * time.Second
)

func main() {
	// D6（GPIO0）は PWM0 のチャンネル A につながっている
	pwm := machine.PWM0
	// 失敗するのはピンや周期の指定が不正なときだけで、再試行しても直らない
	if err := pwm.Configure(machine.PWMConfig{Period: pwmPeriod}); err != nil {
		halt(err)
	}
	channel, err := pwm.Channel(ledPin)
	if err != nil {
		halt(err)
	}
	led := dimmer{pwm: pwm, channel: channel}

	println("phase: blink")
	for i := range blinkCount {
		println("blink", i+1, "/", blinkCount)
		led.set(fadeSteps)
		time.Sleep(blinkInterval)
		led.set(0)
		time.Sleep(blinkInterval)
	}

	println("phase: fade")
	for {
		println("fade: up")
		for level := range fadeSteps + 1 {
			led.set(level)
			time.Sleep(fadeStepInterval)
		}
		println("fade: down")
		for dimmed := range fadeSteps + 1 {
			led.set(fadeSteps - dimmed)
			time.Sleep(fadeStepInterval)
		}
	}
}

// pwmSlice machine の PWM ペリフェラル（型が非公開なので必要なメソッドだけで受ける）
type pwmSlice interface {
	Set(channel uint8, value uint32)
	Top() uint32
}

// dimmer PWM のチャンネル1つで LED の明るさを変える
type dimmer struct {
	pwm     pwmSlice
	channel uint8
}

// set 明るさを 0（消灯）から fadeSteps（全灯）の段階で設定する
func (d dimmer) set(level uint32) {
	d.pwm.Set(d.channel, d.pwm.Top()*level/fadeSteps)
}

// halt シリアルモニタを後から開いても見えるよう、設定の誤りを出し続けて止まる
func halt(err error) {
	for {
		println("pwm config error (fix ledPin / pwmFrequency in the code, not the wiring):", err.Error())
		time.Sleep(haltReportInterval)
	}
}
