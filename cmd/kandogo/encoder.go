package main

import (
	"machine"
	"sync/atomic"

	"github.com/tamachi-go/kandogo/internal/quadrature"
)

// detentPhase デテント位置での A/B の位相
//
// EC12 の 1 クリック 1 パルス品は接点が開いていて、プルアップで A/B とも High になる（cmd/encoder で確認済み）
const detentPhase = quadrature.PhaseAHighBHigh

// encoder GPIO 割り込みで A/B の変化を受け取り、回したクリック数を貯めておく
//
// OLED の転送（1 フレーム約 25ms）中に回しても遷移を取りこぼさないよう、ポーリングではなく割り込みで読む
type encoder struct {
	// steps 前回の Take から貯まった向き付きのクリック数
	//
	// 割り込みハンドラが足し、メインループが Take で取り出すので atomic にする
	steps atomic.Int32
}

// newEncoder a/b を内蔵プルアップの入力にし、両エッジの割り込みで回転を数え始めた encoder を返す
func newEncoder(a, b machine.Pin) *encoder {
	pullUp := machine.PinConfig{Mode: machine.PinInputPullup}
	a.Configure(pullUp)
	b.Configure(pullUp)

	readPhase := func() quadrature.Phase {
		return quadrature.PhaseOf(a.Get(), b.Get())
	}
	// decoder は割り込みハンドラの中だけで使う（メインループからは触らない）
	decoder := quadrature.NewDecoder(detentPhase, readPhase())
	e := &encoder{}
	// 割り込みの中ではアロケーションしない（Update と atomic の足し算だけ）
	// A と B のどちらの変化でも、その時点の両方のピンを読んでデコーダーに渡す
	onChange := func(machine.Pin) {
		switch decoder.Update(readPhase()) {
		case quadrature.Forward:
			e.steps.Add(1)
		case quadrature.Backward:
			e.steps.Add(-1)
		case quadrature.None:
		}
	}
	for _, pin := range []machine.Pin{a, b} {
		if err := pin.SetInterrupt(machine.PinToggle, onChange); err != nil {
			halt("encoder interrupt", err)
		}
	}
	return e
}

// Take 前回の Take から回したクリック数（Forward の向きが正）を返して 0 に戻す
func (e *encoder) Take() int {
	return int(e.steps.Swap(0))
}
