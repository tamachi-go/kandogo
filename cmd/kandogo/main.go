// Kandogo 熱燗マシンの本体
//
// エンコーダーで燗のプリセットを選び、決定ボタンで加熱を始め、酒温が目標に届いたらブザーと LED で知らせて保温に移る
// 加熱中・保温中は決定ボタンの長押しで中止し、保温中の短押しで保温の上限を延ばす
// ヒーターは酒温・水温から出力率を決めて時間比例で ON/OFF し、safety が異常と判定したらすぐ止めて、ボタンで確かめるまで止めたままにする
//
// 設計上の限界（詳しくは internal/heater と internal/safety の doc）:
// 止めて再開するたびに（長押しの中止も含む）、空焚きでも上昇率で止めるまで最短 30 秒は加熱でき、最後の砦は温度ヒューズ（99℃）
// 加熱時間の上限も再開で最初から数え直す
// パニックやメインループの停止ではゲートが最後の状態のまま最大 watchdogTimeout（3 秒）残り、ウォッチドッグのリセットで OFF に戻る
package main

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/telemetry"
)

// ピン割り当て（docs/hardware.md のピン表と同じ）
const (
	// heaterPin MOSFET のゲート（High でヒーター ON）
	heaterPin = machine.D0
	// oneWirePin DS18B20 ×2 のデータ線（4.7kΩで3.3Vにプルアップ済み）
	oneWirePin = machine.D1
	// buzzerPin 圧電ブザー（ボード定義で GPIO28、PWM6 のチャンネル A）
	buzzerPin = machine.D2
	// sdaPin / sclPin OLED の I2C1（ボード定義の I2C1_SDA_PIN / I2C1_SCL_PIN と同じ）
	sdaPin = machine.D4
	sclPin = machine.D5
	// ledPin エンコーダー LED のアノード側（ボード定義で GPIO0、PWM0 のチャンネル A）
	ledPin = machine.D6
	// encoderPinA / encoderPinB エンコーダーの A/B 相（C は GND、内蔵プルアップで読む）
	//
	// この並びで時計回りが Forward になる（cmd/encoder で確認済み）
	encoderPinA = machine.D8
	encoderPinB = machine.D9
	// buttonPin 決定ボタン（もう一方は GND、内蔵プルアップで読むので押すと Low）
	buttonPin = machine.D10
)

const (
	// loopInterval ボタンの settleTime と時間比例の周期より十分短くする（OLED の転送や 1-Wire の読み取りがある回はその分延びる）
	loopInterval = time.Millisecond
	// heaterPeriod ヒーターの時間比例制御の周期（docs/hardware.md のピン表の D0 の 1〜2 秒）
	//
	// 湯の温まり方（数分）より十分短く、MOSFET の切り替えが多すぎない長さ
	heaterPeriod = 2 * time.Second
	// haltReportInterval 止まったあとに設定の誤りを出し直す間隔
	haltReportInterval = 2 * time.Second
)

func main() {
	// 起動・リセット直後に何よりも先にヒーターを OFF にする
	g := newGate(heaterPin)
	// startWatchdog が印を書き直す前に、前回の運転がウォッチドッグで途切れたかを読む
	restarted := resetByWatchdog()

	a := newApp(g)
	println("kandogo start")
	println(telemetry.Header)
	if restarted {
		println("restarted by watchdog: heater was stopped, press the button to continue")
		a.NotifyRestart()
	}

	// ここから先は halt などで止まり続けるとリセットされる（設定の誤りで止まるのはここより前だけ）
	startWatchdog()
	for {
		machine.Watchdog.Update()
		a.Step(time.Now())
		time.Sleep(loopInterval)
	}
}

// halt シリアルモニタを後から開いても見えるよう、設定の誤りを出し続けて止まる
//
// 失敗するのはピンや周波数の指定が不正なときだけで、再試行しても直らない
// ヒーターは main の最初に OFF にしてあり、ここでは触らない
// ウォッチドッグを動かす前にだけ呼ぶ（動かしたあとに呼ぶとリセットされる）
func halt(what string, err error) {
	for {
		println(what, "config error (fix the constants in cmd/kandogo, not the wiring):", err.Error())
		time.Sleep(haltReportInterval)
	}
}
