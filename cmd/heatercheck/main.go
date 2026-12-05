// Heatercheck D0 のヒーター出力を時間比例制御で ON/OFF し、出力率を 0% → 25% → 50% → 75% → 100% → 0% と順に変えて rounds 回繰り返したら止まる
//
// 今の出力率と ON/OFF の切り替わりをシリアルに出す
// 24V のヒーターはつながず、MOSFET のドレインに 5V → 330Ω → LED のダミー負荷をつないで点灯時間の変化を目で確かめる
// 温度も見ていないので、組み上がった本体（ヒーターつき）には書き込まない
// 本体に誤って書き込んでもヒーターを回し続けないよう、runLimit（約72秒）で D0 を Low にして止まり、そのあとは Low のまま止まった旨を出し続ける
//
// runLimit はループの経過で数えるので、ループが止まると効かない
// 切り替わるたびの println は、ポートを開いたままホストが読まないと送信バッファが埋まって戻らない（cmd/kandogo の log.go の serialLog の doc）
// ポートを開いたまま USB を抜いたときも同じになる（24V 側から 5V を給電するなど、別の電源で動き続けるとき）
// ON にした直後にそこで詰まっても D0 が High のまま残らないよう、ウォッチドッグ（watchdogTimeout = 3 秒）でチップごとリセットする
// リセットのあとは最初から回し直さず、D0 を Low のまま止まって、ウォッチドッグで止めた旨を出し続ける
// 回し直すのは R ボタンか電源の入れ直しのとき
//
// 配線は D0 → 1kΩ → MOSFET ゲート（10kΩ で GND へプルダウン）、ソース → GND
package main

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/timeprop"
)

const (
	// gatePin MOSFET のゲート（ボード定義で GPIO26）で、High でヒーター ON
	gatePin = machine.D0

	// controlPeriod 本体と同じ動きを確かめるので、cmd/kandogo の heaterPeriod と同じ周期にする
	controlPeriod = 2 * time.Second
	// cyclesPerDuty 1 つの出力率で LED の点灯時間を何度か見比べられるよう、1 周期で終わらせない
	cyclesPerDuty = 3
	// dutyHold 1つの出力率を続ける時間（周期の倍数にして、出力率を周期の切れ目で変える）
	dutyHold = cyclesPerDuty * controlPeriod
	// pollInterval On を呼ぶ間隔（周期より十分短くして ON 時間の誤差を小さくする）
	pollInterval = 10 * time.Millisecond

	duty25 timeprop.Permille = 250
	duty50 timeprop.Permille = 500
	duty75 timeprop.Permille = 750

	dutySteps = 6
	// rounds 出力率を1巡させる回数
	//
	// 1巡（dutySteps × dutyHold = 36秒）で全部の出力率を一度ずつ見られる
	// 書き込んでからシリアルモニタを開くまでに1巡目の頭を見逃しても確かめられるよう、2巡にする
	rounds = 2
	// runLimit 全体の実行時間の上限（約72秒）で、本体に誤って書き込んでもヒーターを回し続けないための上限
	runLimit = rounds * dutySteps * dutyHold

	permillePerPercent = 10

	// haltReportInterval 止まったあとに設定の誤りや止めた旨を出し直す間隔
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
	// startWatchdog が印を書き直す前に読む
	if resetByWatchdog() {
		stopAfterWatchdog(g)
	}

	ctrl, err := timeprop.New(controlPeriod)
	if err != nil {
		halt(g, "timeprop", err)
	}

	// ここから先は Update せずに止まり続けるとリセットされる（halt で止まるのはここより前だけ）
	startWatchdog(g)

	println("heatercheck: dummy LED load only, never flash to the unit with the heater")
	println("heatercheck: stops after", int64(runLimit/time.Second), "s")
	on := false // newGate で Low にしている
	// 毎回 0% から始めて 0% で終わる（繰り返しの切れ目でもヒーターが OFF になるように）
	duties := [dutySteps]timeprop.Permille{timeprop.Off, duty25, duty50, duty75, timeprop.Full, timeprop.Off}
	for round := 1; round <= rounds; round++ {
		println("round:", round, "/", rounds)
		for _, duty := range duties {
			ctrl.SetDuty(duty)
			println("duty:", int32(duty)/permillePerPercent, "%")
			on = run(ctrl, g, dutyHold, on)
		}
	}
	stop(g)
}

// run hold の間 ctrl の通りに g を ON/OFF し、切り替わるたびに経過時間（ms）とともに出す
//
// 始める前のゲートの状態 on を受け取り、終わったときの状態を返す
func run(ctrl *timeprop.Controller, g gate, hold time.Duration, on bool) bool {
	start := time.Now()
	for elapsed := time.Duration(0); elapsed < hold; elapsed = time.Since(start) {
		machine.Watchdog.Update()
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

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// halt シリアルモニタを後から開いても見えるよう、設定の誤りを出し続けて止まる
//
// ヒーターが ON のまま止まらないよう、先に g を OFF にする
// ウォッチドッグを動かす前にだけ呼ぶ（動かしたあとに呼ぶとリセットされる）
func halt(g gate, what string, err error) {
	g.Off()
	for {
		println(what, "config error (fix the constants in cmd/heatercheck, not the wiring):", err.Error())
		time.Sleep(haltReportInterval)
	}
}

// stop 上限まで回し終えたあと、g を OFF にしたまま止まる
//
// シリアルモニタを後から開いても止まっているとわかるよう、止めた旨を出し直す
// ここで println が詰まってもウォッチドッグでリセットされ、stopAfterWatchdog で Low のまま止まる
func stop(g gate) {
	g.Off()
	for {
		machine.Watchdog.Update()
		println("heatercheck: stopped after", int64(runLimit/time.Second), "s, D0 stays low (reset to run again)")
		time.Sleep(haltReportInterval)
	}
}

// stopAfterWatchdog ウォッチドッグでリセットされたあと、回し直さずに g を OFF にしたまま止まる
//
// リセットのたびに最初から回すと、詰まるたびに ON が繰り返され、runLimit の上限がなくなるため
// リセットのあとのウォッチドッグの状態に頼らないよう、この起動でも startWatchdog で設定し直してから Update を続ける
// 設定し直さないと Update が LOAD に 0 を書くだけになり、ENABLE が残っていればすぐリセットを繰り返す
// 詰まって再びリセットされても印が残るのでここに戻る
func stopAfterWatchdog(g gate) {
	g.Off()
	startWatchdog(g)
	for {
		machine.Watchdog.Update()
		println("heatercheck: restarted by watchdog (serial stalled), D0 stays low (reset to run again)")
		time.Sleep(haltReportInterval)
	}
}
