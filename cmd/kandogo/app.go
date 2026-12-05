package main

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/board"
	"github.com/tamachi-go/kandogo/internal/loop"
)

// newApp OFF にしてある g と、ほかの機器を用意して、メインループを進める loop.Runner を返す
//
// interface にはここで 1 回だけ入れて使い続ける
// light と soundPlayer はポインタより大きい値なので、値のまま入れるとヒープに写しが確保される（中身を共有するためにもポインタで渡す）
// board.Gate は machine.Pin（1 バイト）だけの値なので、値のまま interface に入れても確保されない
func newApp(g board.Gate) *loop.Runner[*button, *probes, *display] {
	led := newLight(machine.PWM0, board.LEDPin)
	b, err := board.NewBuzzer(machine.PWM6, board.BuzzerPin)
	if err != nil {
		halt("buzzer pwm", err)
	}
	sounds := startSoundPlayer(b)
	now := time.Now()
	r, err := loop.New(loop.Devices[*button, *probes, *display]{
		Gate:    g,
		Sounds:  &sounds,
		Light:   &led,
		Encoder: newEncoder(board.EncoderPinA, board.EncoderPinB),
		Button:  newButton(board.ButtonPin, now),
		Display: newDisplay(machine.I2C1, board.SDAPin, board.SCLPin),
		Probes:  newProbes(board.OneWirePin),
		Log:     &serialLog{},
	}, board.HeaterPeriod, now)
	if err != nil {
		halt("heater", err)
	}
	return r
}
