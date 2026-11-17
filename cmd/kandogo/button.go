package main

import (
	"machine"
	"time"

	"github.com/tamachi-go/kandogo/internal/debounce"
)

// settleTime 押した・離したと確定するまで入力が変わらずに続く時間
//
// タクトスイッチのチャタリングは数 ms 程度なので余裕を見ている（cmd/button と同じ）
const settleTime = 20 * time.Millisecond

// button メインループでポーリングし、チャタリングを除いた決定ボタン
type button struct {
	pin    machine.Pin
	filter *debounce.Filter
}

// newButton pin を内蔵プルアップの入力にし、時刻 now の押下状態から始まる button を返す
func newButton(pin machine.Pin, now time.Time) *button {
	pin.Configure(machine.PinConfig{Mode: machine.PinInputPullup})
	b := &button{pin: pin}
	b.filter = debounce.New(settleTime, b.pressed(), now)
	return b
}

// Update 時刻 now の入力を読み、押下状態が確定して変わったときだけ Change と true を返す
func (b *button) Update(now time.Time) (debounce.Change, bool) {
	return b.filter.Update(now, b.pressed())
}

// Active 確定している押下状態を返す（押されていたら true）
func (b *button) Active() bool {
	return b.filter.Active()
}

// pressed 押すと GND に落ちるので Low のとき true
func (b *button) pressed() bool {
	return !b.pin.Get()
}
