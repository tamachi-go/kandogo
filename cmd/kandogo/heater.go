package main

import (
	"machine"

	"github.com/tamachi-go/kandogo/internal/ui"
)

// heater MOSFET のゲートにつないだヒーター出力
type heater struct {
	pin machine.Pin
}

// newHeater pin を出力にして、すぐ Low（ヒーター OFF）にした heater を返す
func newHeater(pin machine.Pin) heater {
	pin.Configure(machine.PinConfig{Mode: machine.PinOutput})
	pin.Low()
	return heater{pin: pin}
}

// Update 操作画面の状態からヒーター出力を決める
//
// ステップ3ではヒーターを制御しないので、状態にかかわらず常に OFF にする
// TODO: ステップ4で state が Selecting 以外のとき時間比例制御で ON/OFF する（安全判定はステップ5）
func (h heater) Update(_ ui.State) {
	h.pin.Low()
}
