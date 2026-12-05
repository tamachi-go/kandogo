package main

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/loop"
)

// newApp OFF にしてある g と、ほかの機器を用意して、メインループを進める loop.Runner を返す
//
// 機器はポインタで渡す（値で渡すと interface に入れるときにヒープに確保される。ここで 1 回だけ入れて使い続ける）
func newApp(g *gate) *loop.Runner[*button, *probes, *display] {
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
