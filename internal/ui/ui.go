// Package ui 操作画面の状態遷移（プリセット選択 → 加熱中 → 保温中）
//
// 入力（エンコーダー・ボタン・酒温・時刻）を受け取って状態を進め、ブザーやヒーターなどの出力は Action として返す
// 実際の I/O は呼び出し側が行うので、machine に依存せずホストでテストできる
package ui

import (
	"time"

	"github.com/tamachi-go/kandogo/internal/debounce"
	"github.com/tamachi-go/kandogo/internal/preset"
	"github.com/tamachi-go/kandogo/internal/quadrature"
	"github.com/tamachi-go/kandogo/internal/temperature"
)

// LongPress 加熱・保温を中止する長押しとみなす押し続けた時間
const LongPress = time.Second

// State 操作画面の状態
type State int

const (
	// Selecting プリセットを選んでいる
	Selecting State = iota
	// Heating 選んだプリセットの目標に向けて加熱している
	Heating
	// Holding 目標に到達して保温している
	Holding
)

// String 状態を人が読める形で返す
func (s State) String() string {
	switch s {
	case Selecting:
		return "selecting"
	case Heating:
		return "heating"
	case Holding:
		return "holding"
	default:
		return "unknown"
	}
}

// Action 呼び出し側が行う出力の組み合わせ（ビットの集合）
//
// ヒーター出力は Action のエッジではなく、State() が Selecting 以外かどうかから毎ループ決めること
// Action はブザー・LED など 1 回だけの演出に使う（取りこぼしてもヒーターが ON のまま残らないようにするため）
type Action uint8

const (
	// StartHeating 選んだプリセットで加熱を始める
	StartHeating Action = 1 << iota
	// StopHeating 加熱・保温をやめてヒーターを OFF にする
	StopHeating
	// PlayReached 目標に到達したことをブザーで知らせる
	PlayReached
	// LightOn 到達を知らせる LED を点ける
	LightOn
	// LightOff 到達を知らせる LED を消す
	LightOff
)

// NoAction 出力なし
const NoAction Action = 0

// Has a が want をすべて含むか返す
func (a Action) Has(want Action) bool {
	return a&want == want
}

// Machine 操作画面の状態と、選んでいるプリセット・ボタンの押下状況を持つ
type Machine struct {
	state    State
	presets  []preset.Preset
	selected int
	// armed 次の押下を操作として受け付けるか
	//
	// 起動時の押しっぱなしや、決定・中止に使った押下を離すまでは false にして、同じ押下で次の操作が起きないようにする
	armed bool
	// held 押下を受け付けて押し続けている（長押しを数えている）
	held      bool
	heldSince time.Time
	reachedAt time.Time
}

// New プリセット選択の状態から始まる Machine を返す
//
// buttonHeld には起動時のボタンの状態を渡す（押されていたら一度離されるまで押下を受け付けない）
func New(buttonHeld bool) *Machine {
	return &Machine{state: Selecting, presets: preset.All(), armed: !buttonHeld}
}

// State 現在の状態を返す
func (m *Machine) State() State {
	return m.state
}

// Selected 選んでいる（加熱中・保温中は決定した）プリセットを返す
func (m *Machine) Selected() preset.Preset {
	return m.presets[m.selected]
}

// SelectedIndex 選んでいるプリセットが preset.All() の何番目かを返す
func (m *Machine) SelectedIndex() int {
	return m.selected
}

// ReachedAt 目標に到達した時刻を返す（保温中のときだけ意味がある）
func (m *Machine) ReachedAt() time.Time {
	return m.reachedAt
}

// Rotate エンコーダーの step だけ選択を動かす（Forward で目標の高い方へ）
//
// 端では止まり、選択中以外は無視する
func (m *Machine) Rotate(step quadrature.Step) {
	if m.state != Selecting {
		return
	}
	m.selected = min(max(m.selected+int(step), 0), len(m.presets)-1)
}

// Button 確定したボタンの変化 c を受け取り、必要な出力を返す
//
// 選択中に押すと決定して加熱を始め、加熱中・保温中は LongPress 以上押し続けると中止する
// cmd は毎ループ debounce の Update → Button（変化があったときだけ）→ Tick の順で呼ぶ前提
func (m *Machine) Button(c debounce.Change) Action {
	if !c.Active {
		action := m.checkLongPress(c.Since)
		m.held = false
		m.armed = true
		return action
	}
	if !m.armed {
		return NoAction
	}
	if m.state == Selecting {
		m.state = Heating
		m.armed = false
		return StartHeating
	}
	m.held = true
	m.heldSince = c.Since
	return NoAction
}

// Tick 時刻 now を受け取り、押し続けたボタンが LongPress に達していたら中止する
//
// 長押しを離す前に中止できるよう、ボタンの変化がなくても毎ループ Button のあとに呼ぶこと
func (m *Machine) Tick(now time.Time) Action {
	return m.checkLongPress(now)
}

// UpdateSake 時刻 now の酒温 sake を受け取り、加熱中に目標へ到達していたら保温に移る
//
// sake には検証済みの値だけ渡す（読めなかった・異常値のときは呼ばないので到達しない）
func (m *Machine) UpdateSake(now time.Time, sake temperature.MilliCelsius) Action {
	if m.state != Heating || sake < m.Selected().Target {
		return NoAction
	}
	m.state = Holding
	m.reachedAt = now
	return PlayReached | LightOn
}

// checkLongPress 時刻 now の時点で LongPress 以上押し続けていたら中止する
func (m *Machine) checkLongPress(now time.Time) Action {
	if !m.held || m.state == Selecting || now.Sub(m.heldSince) < LongPress {
		return NoAction
	}
	return m.abort()
}

// abort 加熱・保温をやめて選択に戻る
//
// 押している途中のボタンは離すまで受け付けない
func (m *Machine) abort() Action {
	m.state = Selecting
	m.held = false
	m.armed = false
	m.reachedAt = time.Time{}
	return StopHeating | LightOff
}
