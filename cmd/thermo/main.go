// Thermo 1-Wire バス上の DS18B20 の ROM コードと温度をシリアルに出し続ける
//
// どのプローブが水温・酒温かは、片方を手で温めて出力の変化で見分ける
package main

import (
	"machine"
	"time"

	"tinygo.org/x/drivers/onewire"

	"github.com/tamachi-go/kandogo/internal/romcode"
	"github.com/tamachi-go/kandogo/internal/thermometer"
)

const (
	// oneWirePin DS18B20 ×2 のデータ線（4.7kΩで3.3Vにプルアップ済み）
	oneWirePin = machine.D1
	// expectedSensors 水温と酒温
	expectedSensors = 2
	readInterval    = time.Second
)

func main() {
	bus := onewire.New(oneWirePin)
	var sensors []romcode.Code
	for {
		start := time.Now()
		// 抜き差しや起動直後の取りこぼしに備え、揃うまで毎回探し直す
		if len(sensors) < expectedSensors {
			sensors = discover(bus, sensors)
		}
		measure(bus, sensors)
		time.Sleep(readInterval - time.Since(start))
	}
}

func discover(bus thermometer.Searcher, known []romcode.Code) []romcode.Code {
	sensors, err := thermometer.Discover(bus, known)
	if err != nil {
		println(err.Error())
	}
	for _, c := range sensors[len(known):] {
		println("found sensor", c.String())
	}
	if len(sensors) < expectedSensors {
		println("sensors found:", len(sensors), "expected:", expectedSensors)
	}
	return sensors
}

func measure(bus thermometer.Bus, sensors []romcode.Code) {
	if len(sensors) == 0 {
		return
	}
	// 寄生電源のセンサーがあると変換中にバスが Low に張り付くので、変換させない
	if err := thermometer.CheckPower(bus); err != nil {
		println("power:", err.Error())
		return
	}
	if err := thermometer.ConvertAll(bus); err != nil {
		println("convert:", err.Error())
		return
	}
	time.Sleep(thermometer.ConversionTime)
	for _, c := range sensors {
		t, err := thermometer.Read(bus, c)
		if err != nil {
			println(c.String(), "error:", err.Error())
			continue
		}
		println(c.String(), t.String(), "C")
	}
}
