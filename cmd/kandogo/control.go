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
