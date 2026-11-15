// Blink は XIAO RP2040 の基板上 LED を点滅させる。
package main

import (
	"machine"
	"time"
)

func main() {
	led := machine.LED
	led.Configure(machine.PinConfig{Mode: machine.PinOutput})

	// ユーザー LED（赤, GPIO17）はアクティブローなので Low で点灯する。
	for {
		led.Low()
		time.Sleep(500 * time.Millisecond)
		led.High()
		time.Sleep(500 * time.Millisecond)
	}
}
