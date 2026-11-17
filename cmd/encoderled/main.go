// Encoderled ロータリーエンコーダー内蔵の赤 LED を点滅させたあと、PWM で明るさをゆっくり上げ下げする
//
// どの段階かをシリアルに出す
// 配線は D6 → 330Ω → LED ⊕、LED ⊖ → GND のアクティブハイ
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
	// pwmPeriod PWM の周期（ns）
	pwmPeriod = uint64(time.Second / pwmFrequency)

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
	pwm := machine.PWM0
	// 失敗するのはピンや周期の指定が不正なときだけで、再試行しても直らない
	if err := pwm.Configure(machine.PWMConfig{Period: pwmPeriod}); err != nil {
		halt(err)
	}
	channel, err := pwm.Channel(ledPin)
	if err != nil {
		halt(err)
	}
	// setLevel 明るさを 0（消灯）から fadeSteps（全灯）の段階で設定する
	setLevel := func(level uint32) {
		pwm.Set(channel, pwm.Top()*level/fadeSteps)
	}

	println("phase: blink")
	for i := range blinkCount {
		println("blink", i+1, "/", blinkCount)
		setLevel(fadeSteps)
		time.Sleep(blinkInterval)
		setLevel(0)
		time.Sleep(blinkInterval)
	}

	println("phase: fade")
	for {
		println("fade: up")
		for level := range fadeSteps + 1 {
			setLevel(level)
			time.Sleep(fadeStepInterval)
		}
		println("fade: down")
		// 端の値は上りで出しているので、下りは fadeSteps-1 から 1 までにして端で止まらないようにする
		for level := fadeSteps - 1; level > 0; level-- {
			setLevel(level)
			time.Sleep(fadeStepInterval)
		}
	}
}

// halt シリアルモニタを後から開いても見えるよう、設定の誤りを出し続けて止まる
func halt(err error) {
	for {
		println("pwm config error (fix ledPin / pwmFrequency in the code, not the wiring):", err.Error())
		time.Sleep(haltReportInterval)
	}
}
