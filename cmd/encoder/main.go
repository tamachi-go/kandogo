// Encoder ロータリーエンコーダーを回すたびに、積算した位置と向き、A/B の生の状態をシリアルに出す
//
// 時計回りで位置が減るときは encoderPinA と encoderPinB を入れ替える
// start ab= は起動時の位相で、リセット直後は USB の再接続中に流れて読めないことがある
package main

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/quadrature"
)

const (
	// encoderPinA エンコーダーの A 相（C は GND、内蔵プルアップで読む）
	encoderPinA = machine.D8
	// encoderPinB エンコーダーの B 相
	encoderPinB = machine.D9
	// detentPhase デテント位置での A/B の位相
	//
	// EC12 の 1 クリック 1 パルス品は接点が開いていて、プルアップで A/B とも High になる（実機で確認済み）
	detentPhase = quadrature.PhaseAHighBHigh
	// pollInterval A/B を読む間隔
	//
	// 確認用なので 1ms ポーリングにする（本番の cmd/kandogo は割り込みで読む）
	// 速回しでの取りこぼしはデコーダーがデテントで吸収する
	pollInterval = time.Millisecond
)

func main() {
	pullUp := machine.PinConfig{Mode: machine.PinInputPullup}
	encoderPinA.Configure(pullUp)
	encoderPinB.Configure(pullUp)

	current := readPhase()
	println("start ab=" + current.String())
	decoder := quadrature.NewDecoder(detentPhase, current)
	position := 0
	for {
		current = readPhase()
		if step := decoder.Update(current); step != quadrature.None {
			position += int(step)
			println("position:", position, "direction:", step.String(), "ab="+current.String())
		}
		time.Sleep(pollInterval)
	}
}

func readPhase() quadrature.Phase {
	return quadrature.PhaseOf(encoderPinA.Get(), encoderPinB.Get())
}
