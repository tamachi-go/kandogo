// Package board kandogo の基板（Seeed XIAO RP2040 と、つないだ部品）の配線と、cmd の間で同じでなければならない部品の値・ヒーターのゲート・ブザー・ウォッチドッグ
//
// 本体（cmd/kandogo）と確認用プログラム（cmd/thermo など）が同じものを使い、片方だけ直されることがないようにする
// 確認用プログラムが本体と違う値を意図して使うもの（ポーリングの間隔・PWM の明るさなど）は、それぞれの cmd に置く
package board

import "machine"

// ピン割り当て（docs/hardware.md の「ピン割り当て」の表と同じ）
//
// 配線を変えたら表とここを一緒に直す
const (
	// HeaterPin MOSFET のゲート（GP26）で、High でヒーター ON
	HeaterPin = machine.D0
	// OneWirePin DS18B20 ×2 のデータ線（GP27、4.7kΩで3.3Vにプルアップ済み）
	OneWirePin = machine.D1
	// BuzzerPin 圧電ブザーの片側（GP28、PWM6 のチャンネル A）
	BuzzerPin = machine.D2
	// SDAPin / SCLPin OLED の I2C1（ボード定義の I2C1_SDA_PIN（GP6）/ I2C1_SCL_PIN（GP7）と同じ）
	SDAPin = machine.D4
	SCLPin = machine.D5
	// LEDPin エンコーダー LED のアノード側（GP0、PWM0 のチャンネル A）で、High で点灯
	LEDPin = machine.D6
	// EncoderPinA / EncoderPinB エンコーダーの A/B 相（GP2 / GP4、C は GND、内蔵プルアップで読む）
	//
	// この並びで時計回りが Forward になる（cmd/encoder で確認済み）
	// 時計回りで位置が減るときは入れ替える
	EncoderPinA = machine.D8
	EncoderPinB = machine.D9
	// ButtonPin 決定ボタン（GP3、もう一方は GND、内蔵プルアップで読むので押すと Low）
	ButtonPin = machine.D10
)
