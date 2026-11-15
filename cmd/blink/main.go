// Blink XIAO RP2040 の基板上 LED を点滅させる
package main

import (
	"machine"
	"time"
)

const blinkInterval = 500 * time.Millisecond

func main() {
	led := machine.LED
	led.Configure(machine.PinConfig{Mode: machine.PinOutput})

	// ユーザー LED（赤, GPIO17）はアクティブローなので Low で点灯する
	for {
		led.Low()
		time.Sleep(blinkInterval)
		led.High()
		time.Sleep(blinkInterval)
	}
}
