// Package debounce 機械接点のチャタリングを除き、一定時間続いた入力だけを状態の変化として確定する
//
// 時刻は呼び出し側が渡すので、machine に依存せずホストでテストできる
package debounce

import "time"

// Change 確定した状態の変化
type Change struct {
	// Active 変化後の状態（ボタンなら押されているとき true）
	Active bool
	// Since 入力が変化後の状態に切り替わり始めた時刻（確定した時刻ではない）
	//
	// 2 つの Change の Since の差がそのまま状態の続いた時間になる
	Since time.Time
}

// Filter 入力を順に受け取り、settle 以上変わらなかったときだけ状態を切り替える
type Filter struct {
	settle time.Duration
	stable bool
	// raw 最後に受け取った入力
	raw bool
	// rawSince raw になった時刻
	rawSince time.Time
}

// New 確定までの時間 settle、初期状態 initial、現在時刻 now から Filter を返す
func New(settle time.Duration, initial bool, now time.Time) *Filter {
	return &Filter{settle: settle, stable: initial, raw: initial, rawSince: now}
}

// Update 時刻 now の入力 raw を受け取り、状態が確定して変わったときだけ Change と true を返す
//
// チャタリングより短い周期で呼ぶこと
func (f *Filter) Update(now time.Time, raw bool) (Change, bool) {
	if raw != f.raw {
		f.raw = raw
		f.rawSince = now
	}
	if raw == f.stable || now.Sub(f.rawSince) < f.settle {
		return Change{}, false
	}
	f.stable = raw
	return Change{Active: raw, Since: f.rawSince}, true
}

// Active 確定している状態を返す
func (f *Filter) Active() bool {
	return f.stable
}
