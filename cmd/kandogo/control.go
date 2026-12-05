package main

import (
	"time"

	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/ui"
)

// react safety の判定 st を操作画面 m に伝え（ui.Machine.React）、止めたらシリアルに記録して、必要な出力を返す
func react(m *ui.Machine, st safety.Status, measured, buttonHeld bool, now time.Time) ui.Action {
	action, stopped := m.React(st, measured, buttonHeld, now)
	if stopped {
		println("stopped:", st.Reason.String())
	}
	return action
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
