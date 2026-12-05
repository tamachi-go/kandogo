package main

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/loop"
)

// newApp OFF にしてある g と、ほかの機器を用意して、メインループを進める loop.Runner を返す
//
// interface にはここで 1 回だけ入れて使い続ける
// light と soundPlayer はポインタより大きい値なので、値のまま入れるとヒープに写しが確保される（中身を共有するためにもポインタで渡す）
// gate は machine.Pin（1 バイト）だけの値なので、値のまま interface に入れても確保されない
func newApp(g gate) *loop.Runner[*button, *probes, *display] {
	led := newLight(machine.PWM0, ledPin)
	sounds := startSoundPlayer(newBuzzer(machine.PWM6, buzzerPin))
	now := time.Now()
	r, err := loop.New(loop.Devices[*button, *probes, *display]{
		Gate:    g,
		Sounds:  &sounds,
		Light:   &led,
		Encoder: newEncoder(encoderPinA, encoderPinB),
		Button:  newButton(buttonPin, now),
		Display: newDisplay(machine.I2C1, sdaPin, sclPin),
		Probes:  newProbes(oneWirePin),
		Log:     &serialLog{},
	}, heaterPeriod, now)
	if err != nil {
		halt("heater", err)
	}
	return r
}
