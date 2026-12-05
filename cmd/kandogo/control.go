package main

import (
	"time"

	"github.com/tamachi-go/kandogo/internal/eta"
	"github.com/tamachi-go/kandogo/internal/preset"
	"github.com/tamachi-go/kandogo/internal/quadrature"
	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/screen"
	"github.com/tamachi-go/kandogo/internal/ui"
)

// rotate エンコーダーから受け取った steps（向き付きのクリック数）だけ選択を動かす
func rotate(m *ui.Machine, steps int) {
	step := quadrature.Forward
	if steps < 0 {
		step = quadrature.Backward
		steps = -steps
	}
	for range steps {
		m.Rotate(step)
	}
}

// react safety の判定 st を操作画面に伝え、必要な出力を返す
//
// 止める理由があれば停止の画面にし（buttonHeld は今のボタンの押下状態）、
// 測り終えた回（measured）だけ検証済みの水温・酒温を渡す（85℃ などの誤った値で到達させないため）
func react(m *ui.Machine, st safety.Status, measured, buttonHeld bool, now time.Time) ui.Action {
	var action ui.Action
	if st.Reason != safety.None {
		action |= m.Stop(ui.Fault{Reason: st.Reason}, buttonHeld)
		if action != ui.NoAction {
			println("stopped:", st.Reason.String())
		}
	}
	if measured && st.Water.Valid {
		m.UpdateWater(st.Water.Temp)
	}
	if measured && st.Sake.Valid {
		action |= m.UpdateSake(now, st.Sake.Temp)
	}
	return action | m.UpdateHolding(st.HoldingWarning)
}

// perform ui の Action のうち、ブザーと LED の演出を行う（extended は保温を延ばせたか）
//
// ヒーターはここでは触らない（状態と safety の判定から毎ループ決める）
func perform(action ui.Action, extended bool, sounds soundPlayer, led light) {
	// 待ちに入れられる音は 1 つだけなので、同じループで重なったら知らせる意味の大きいものを鳴らす
	// 決定と到達が同じループで来る（決定した時点で酒温が目標以上）ときは到達音、止めたときは異常音
	switch {
	case action.Has(ui.PlayAlarm):
		sounds.Alarm()
	case action.Has(ui.PlayReached):
		sounds.Reached()
	case action.Has(ui.PlayWarning):
		sounds.Warning()
	case action.Has(ui.StartHeating), action.Has(ui.StopHeating), action.Has(ui.ClearFault), extended:
		sounds.Click()
	}
	// 点灯と消灯が同時に来ることはないが、来たら消灯を優先する
	switch {
	case action.Has(ui.LightOff):
		led.Off()
	case action.Has(ui.LightOn):
		led.On()
	}
}

// view 画面の組み立てに使う値を集める
func view(m *ui.Machine, presets []preset.Preset, st safety.Status, est *eta.Estimator, now time.Time) screen.View {
	left, leftKnown := est.Left(now)
	return screen.View{
		State:            m.State(),
		Presets:          presets,
		Selected:         m.SelectedIndex(),
		Sake:             screen.Reading(st.Sake),
		Water:            screen.Reading(st.Water),
		Elapsed:          now.Sub(m.ReachedAt()),
		HeatingElapsed:   now.Sub(m.HeatingAt()),
		HeatingLeft:      left,
		HeatingLeftKnown: leftKnown,
		HoldingLeft:      st.HoldingLeft,
		HoldingWarning:   st.HoldingWarning,
		CanExtend:        st.CanExtend,
		WarmWater:        m.WarmWater(),
		Fault:            m.Fault(),
	}
}
