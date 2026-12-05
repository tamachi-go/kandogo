package board

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/quadrature"
)

const (
	// HeaterPeriod ヒーターの時間比例制御の周期（docs/hardware.md のピン表の D0 の 1〜2 秒）
	//
	// 湯の温まり方（数分）より十分短く、MOSFET の切り替えが多すぎない長さ
	// cmd/heatercheck は本体と同じ動きを確かめるので、同じ周期で回す
	HeaterPeriod = 2 * time.Second

	// ButtonSettleTime 決定ボタンを押した・離したと確定するまで入力が変わらずに続く時間
	//
	// タクトスイッチのチャタリングは数 ms 程度なので余裕を見ている
	ButtonSettleTime = 20 * time.Millisecond

	// EncoderDetent エンコーダーのデテント位置での A/B の位相
	//
	// EC12 の 1 クリック 1 パルス品は接点が開いていて、プルアップで A/B とも High になる（cmd/encoder で確認済み）
	EncoderDetent = quadrature.PhaseAHighBHigh

	// I2CFrequency OLED の I2C1 のクロック
	I2CFrequency = 400 * machine.KHz
	// DisplayAddress OLED モジュールの I2C アドレス（ドライバの既定は 0x3D なので明示する）
	DisplayAddress = 0x3C
)
