package board

import "machine"

// Gate MOSFET のゲートにつないだヒーター出力
//
// ON にするかは呼び出し側が決め、ここではピンに出すだけにする
// machine.Pin（1 バイト）だけの値なので、値のまま interface に入れてもヒープに確保されない
type Gate struct {
	pin machine.Pin
}

// NewGate pin を出力にして、すぐ Low（ヒーター OFF）にした Gate を返す
func NewGate(pin machine.Pin) Gate {
	pin.Configure(machine.PinConfig{Mode: machine.PinOutput})
	pin.Low()
	return Gate{pin: pin}
}

// Set on なら High（ヒーター ON）、そうでなければ Low にする
func (g Gate) Set(on bool) {
	g.pin.Set(on)
}

// Off Low（ヒーター OFF）にする
func (g Gate) Off() {
	g.pin.Low()
}
