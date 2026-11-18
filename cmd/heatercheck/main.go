// Heatercheck D0 のヒーター出力を時間比例制御で ON/OFF し、出力率を 0% → 25% → 50% → 75% → 100% → 0% と順に変えて繰り返す
//
// 今の出力率と ON/OFF の切り替わりをシリアルに出す
// 24V のヒーターはつながず、MOSFET のドレインに 5V → 330Ω → LED のダミー負荷をつないで点灯時間の変化を目で確かめる
// 配線は D0 → 100Ω → MOSFET ゲート（10kΩ で GND へプルダウン）、ソース → GND
package main

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/timeprop"
)

const (
	// gatePin MOSFET のゲート（ボード定義で GPIO26）で、High でヒーター ON
	gatePin = machine.D0

	// controlPeriod 時間比例制御の周期
	controlPeriod = 2 * time.Second
	// cyclesPerDuty 1つの出力率を続ける周期の数
	cyclesPerDuty = 3
	// dutyHold 1つの出力率を続ける時間（周期の倍数にして、出力率を周期の切れ目で変える）
	dutyHold = cyclesPerDuty * controlPeriod
	// pollInterval On を呼ぶ間隔（周期より十分短くして ON 時間の誤差を小さくする）
	pollInterval = 10 * time.Millisecond

	duty25 timeprop.Permille = 250
	duty50 timeprop.Permille = 500
	duty75 timeprop.Permille = 750
	// permillePerPercent ‰ を % にして出すときの割る数
	permillePerPercent = 10

	// haltReportInterval 止まったあとに設定の誤りを出し直す間隔
	haltReportInterval = 2 * time.Second
)

// gate MOSFET のゲートにつないだヒーター出力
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

// Off Low（ヒーター OFF）にする
func (g gate) Off() {
	g.pin.Low()
}

func main() {
	g := newGate(gatePin)

	ctrl, err := timeprop.New(controlPeriod)
	if err != nil {
		halt(g, err)
	}

	on := false // newGate で Low にしている
	// 毎回 0% から始めて 0% で終わる（繰り返しの切れ目でもヒーターが OFF になるように）
	duties := []timeprop.Permille{timeprop.Off, duty25, duty50, duty75, timeprop.Full, timeprop.Off}
	for {
		for _, duty := range duties {
			ctrl.SetDuty(duty)
			println("duty:", int32(duty)/permillePerPercent, "%")
			on = run(ctrl, g, dutyHold, on)
		}
	}
}

// run hold の間 ctrl の通りに g を ON/OFF し、切り替わるたびに経過時間（ms）とともに出す
//
// 始める前のゲートの状態 on を受け取り、終わったときの状態を返す
func run(ctrl *timeprop.Controller, g gate, hold time.Duration, on bool) bool {
	start := time.Now()
	for elapsed := time.Duration(0); elapsed < hold; elapsed = time.Since(start) {
		next := ctrl.On(time.Now())
		g.Set(next)
		if next != on {
			on = next
			println(" ", elapsed.Milliseconds(), "ms:", onOff(on))
		}
		time.Sleep(pollInterval)
	}
	return on
}

// onOff シリアルに出す ON/OFF の表記
func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// halt シリアルモニタを後から開いても見えるよう、設定の誤りを出し続けて止まる
//
// ヒーターが ON のまま止まらないよう、先に g を OFF にする
func halt(g gate, err error) {
	g.Off()
	for {
		println("timeprop config error (fix controlPeriod in the code, not the wiring):", err.Error())
		time.Sleep(haltReportInterval)
	}
}
