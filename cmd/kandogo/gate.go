package main

import (
	"machine"
)

// gate MOSFET のゲートにつないだヒーター出力
//
// ON にするかは internal/heater が毎ループ決め、ここではピンに出すだけにする
type gate struct {
	pin machine.Pin
}

// newGate pin を出力にして、すぐ Low（ヒーター OFF）にした gate を返す
func newGate(pin machine.Pin) gate {
	pin.Configure(machine.PinConfig{Mode: machine.PinOutput})
	pin.Low()
	return gate{pin: pin}
}

// Set on なら High（ヒーター ON）、そうでなければ Low にする
func (g gate) Set(on bool) {
	g.pin.Set(on)
}
