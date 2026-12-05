// Encoder ロータリーエンコーダーを回すたびに、積算した位置と向き、A/B の生の状態をシリアルに出す
//
// 時計回りで位置が減るときは internal/board の EncoderPinA と EncoderPinB を入れ替える
// start ab= は起動時の位相で、リセット直後は USB の再接続中に流れて読めないことがある
package main

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/board"
	"github.com/tamachi-go/kandogo/internal/quadrature"
)

// pollInterval 確認用なので 1ms ポーリングにする（本番の cmd/kandogo は割り込みで読む）
// 速回しでの取りこぼしはデコーダーがデテントで吸収する
const pollInterval = time.Millisecond

func main() {
	pullUp := machine.PinConfig{Mode: machine.PinInputPullup}
	board.EncoderPinA.Configure(pullUp)
	board.EncoderPinB.Configure(pullUp)

	current := readPhase()
	println("start ab=" + current.String())
	decoder := quadrature.NewDecoder(board.EncoderDetent, current)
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
	return quadrature.PhaseOf(board.EncoderPinA.Get(), board.EncoderPinB.Get())
}
