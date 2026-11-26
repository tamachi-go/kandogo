// Package timeprop ヒーターなどの ON/OFF しかできない出力を、一定の周期の中で ON にする時間の割合（出力率）で制御する（時間比例制御）
package timeprop

import (
	"errors"
	"time"
)

// Permille 出力率（‰）
//
// マイコン（RP2040 は FPU なし）で浮動小数を使わず、周期あたりの ON 時間を整数で正確に出すため千分率にする
type Permille int32

const (
	// Off 出力率 0%（常に OFF）
	Off Permille = 0
	// Full 出力率 100%（常に ON）
	Full Permille = 1000
)

// Controller 周期ごとに出力率ぶんの時間だけ ON にする時間比例制御
//
// 周期の頭で ON にし、ON 時間が過ぎたら周期の終わりまで OFF にする
// 出力率を上げても次の周期から反映し、下げたときは今の周期の ON 時間もすぐ切り詰める（止めたいときに待たせないため）
// 周期より十分短い間隔で On を呼び続けること
// ゼロ値は常に OFF を返す（New で作る）
//
// 安全上の注意:
//   - On を呼ばなくなるとピンは最後の状態（ON のこともある）のまま残るので、止めるときは呼び出し側でゲートを Low にする
//   - 排他しないので goroutine 間で共有しない
type Controller struct {
	period time.Duration
	// next 次の周期から使う出力率
	next Permille
	// current 今の周期の出力率（onTime を出力率で表したもの）
	current Permille
	// onTime 今の周期で ON にする時間
	onTime     time.Duration
	cycleStart time.Time
	started    bool
}

// New 周期 period の Controller を出力率 0% で返す
//
// period が 0 以下ならエラーを返す
func New(period time.Duration) (*Controller, error) {
	if period <= 0 {
		return nil, errors.New("timeprop: period must be positive")
	}
	return &Controller{period: period}, nil
}

// SetDuty 出力率を d にする
//
// 範囲外の値は Off から Full の間に収める
// 上げたときは次の周期から、下げたときは今の周期から反映する
func (c *Controller) SetDuty(d Permille) {
	c.next = min(max(d, Off), Full)
	c.current = min(c.current, c.next)
	c.onTime = min(c.onTime, c.onTimeOf(c.next))
}

// Duty 次の周期から使う出力率を返す
func (c *Controller) Duty() Permille {
	return c.next
}

// Current 今の周期で実際に使っている出力率を返す
//
// 上げた出力率は次の周期まで反映しないので、実際の出力を知りたいとき（安全判定に渡すなど）は Duty ではなくこちらを使う
// 時刻が戻ってその周期を OFF にしたときは Off を返す
func (c *Controller) Current() Permille {
	return c.current
}

// On 時刻 now に出力を ON にするなら true を返す
//
// 初めて呼んだときと、前の周期が終わったあとに呼んだときは now から新しい周期を始める
// now が今の周期の始まりより前に戻ったときは、ON に張り付かないよう now から1周期まるごと OFF にする
// 時刻が信用できないときは安全側に倒すため、出力率 100% でもこの周期は OFF にする
func (c *Controller) On(now time.Time) bool {
	if c.period <= 0 {
		return false
	}
	elapsed := now.Sub(c.cycleStart)
	switch {
	case !c.started || elapsed >= c.period:
		c.startCycle(now)
		elapsed = 0
	case elapsed < 0:
		c.cycleStart = now
		c.onTime = 0
		c.current = Off
		elapsed = 0
	}
	return elapsed < c.onTime
}

// startCycle now から新しい周期を始め、その周期の ON 時間を出力率から決める
func (c *Controller) startCycle(now time.Time) {
	c.cycleStart = now
	c.started = true
	c.current = c.next
	c.onTime = c.onTimeOf(c.next)
}

// onTimeOf 出力率 d のときの 1 周期の ON 時間
func (c *Controller) onTimeOf(d Permille) time.Duration {
	return c.period * time.Duration(d) / time.Duration(Full)
}
