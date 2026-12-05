// Package ui 操作画面の状態遷移（プリセット選択 → 加熱中 → 保温中、異常で停止 → 確認で選択に戻る）
//
// 入力（エンコーダー・ボタン・酒温・時刻）を受け取って状態を進め、ブザーやヒーターなどの出力は Action として返す
// 実際の I/O は呼び出し側が行うので、machine に依存せずホストでテストできる
package ui

import (
	"time"

	"github.com/tamachi-go/kandogo/internal/bath"
	"github.com/tamachi-go/kandogo/internal/debounce"
	"github.com/tamachi-go/kandogo/internal/preset"
	"github.com/tamachi-go/kandogo/internal/quadrature"
	"github.com/tamachi-go/kandogo/internal/safety"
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
	// Stopped 異常でヒーターを止め、利用者がボタンを押して確かめるのを待っている（勝手に選択へは戻らない）
	Stopped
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
	case Stopped:
		return "stopped"
	default:
		return "unknown"
	}
}

// Phase 状態を safety に渡す運転の段階にする（加熱中・保温中以外はヒーターを使わない Idle）
func (s State) Phase() safety.Phase {
	switch s {
	case Heating:
		return safety.Heating
	case Holding:
		return safety.Holding
	case Selecting, Stopped:
	}
	return safety.Idle
}

// Action 呼び出し側が行う出力の組み合わせ（ビットの集合）
//
// ヒーター出力は Action のエッジではなく、State() が Heating か Holding かどうかから毎ループ決めること
// Action はブザー・LED など 1 回だけの演出と、safety への 1 回だけの指示に使う（取りこぼしてもヒーターが ON のまま残らないようにするため）
type Action uint16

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
	// PlayAlarm 異常で止めたことをブザーで知らせる
	PlayAlarm
	// PlayWarning 保温の残り時間が少ないことをブザーで知らせる
	PlayWarning
	// ExtendHolding 保温中の短押しで、保温の上限を延ばすよう頼まれた（safety.Monitor.ExtendHolding を呼ぶ）
	ExtendHolding
	// ClearFault 停止を利用者が確かめた（safety.Monitor.Reset を呼ぶ）
	ClearFault
)

// NoAction 出力なし
const NoAction Action = 0

// Has a が want をすべて含むか返す
func (a Action) Has(want Action) bool {
	return a&want == want
}

// Fault 止めた原因
type Fault struct {
	// Reason safety が止めた理由（Watchdog のときは safety.None）
	Reason safety.Reason
	// Watchdog 前回の運転がウォッチドッグのリセットで途切れた
	Watchdog bool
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
	// heldIn 受け付けた押下を押し始めたときの状態（保温中に押し始めた短押しだけを延長とみなすため）
	heldIn State
	// heatingAt 加熱を始めた（決定ボタンを押し始めた）時刻
	heatingAt time.Time
	reachedAt time.Time
	fault     Fault
	// warned 保温の残り時間の警告を鳴らした（警告が解けるまで鳴らし直さない）
	warned bool
	// waterPending 加熱を始めてから、まだ水温を受け取っていない
	waterPending bool
	// warmWater 加熱を始めたときに水温がすでに bath.WarmWaterLimit を超えていた（その境以下に下がったら解く）
	warmWater bool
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

// Presets 選べるプリセットを preset.All() の並びで返す（SelectedIndex はこの中の位置）
//
// 毎ループ作り直さないよう Machine が持つスライスをそのまま返すので、呼び出し側で書き換えないこと
func (m *Machine) Presets() []preset.Preset {
	return m.presets
}

// HeatingAt 加熱を始めた（決定ボタンを押し始めた）時刻を返す（加熱中・保温中のときだけ意味がある）
//
// 止めてから加熱し直したときは、し直した時刻になる
func (m *Machine) HeatingAt() time.Time {
	return m.heatingAt
}

// ReachedAt 目標に到達した時刻を返す（保温中のときだけ意味がある）
func (m *Machine) ReachedAt() time.Time {
	return m.reachedAt
}

// Fault 止めた原因を返す（Stopped のときだけ意味がある）
func (m *Machine) Fault() Fault {
	return m.fault
}

// WarmWater 加熱を始めたときに水温がすでに bath.WarmWaterLimit を超えていて、まだその境以下に下がっていないかを返す（加熱中だけ true になる）
//
// 給湯器のお湯などで湯が熱すぎると、ヒーターを切っても酒温が目標を超えるので、湯をうめるよう知らせるため
func (m *Machine) WarmWater() bool {
	return m.state == Heating && m.warmWater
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

// RotateBy エンコーダーから受け取った steps（向き付きのクリック数、正で目標の高い方へ）だけ選択を動かす
//
// Rotate を steps の向きに |steps| 回呼んだのと同じになる（端では止まり、選択中以外は無視する）
func (m *Machine) RotateBy(steps int) {
	if m.state != Selecting {
		return
	}
	m.selected = min(max(m.selected+steps, 0), len(m.presets)-1)
}

// Button 確定したボタンの変化 c を受け取り、必要な出力を返す
//
// 選択中に押すと決定して加熱を始め、加熱中・保温中は LongPress 以上押し続けると中止する
// 保温中に LongPress より短く押して離すと保温の延長を頼み、停止中に押すと確かめたとして選択に戻る
// 呼び出し側（internal/loop）は毎ループ debounce の Update → Button（変化があったときだけ）→ Tick の順で呼ぶ前提
func (m *Machine) Button(c debounce.Change) Action {
	if !c.Active {
		return m.release(c.Since)
	}
	if !m.armed {
		return NoAction
	}
	switch m.state {
	case Selecting:
		m.state = Heating
		m.armed = false
		m.heatingAt = c.Since
		m.waterPending = true
		m.warmWater = false
		return StartHeating
	case Stopped:
		m.state = Selecting
		m.armed = false
		m.fault = Fault{}
		return ClearFault
	case Heating, Holding:
	}
	m.held = true
	m.heldSince = c.Since
	m.heldIn = m.state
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

// UpdateWater 水温 water を受け取り、加熱を始めてから最初の水温が bath.WarmWaterLimit を超えていたら WarmWater で知らせる（その境以下に下がったら解く）
//
// water には検証済みの値だけ渡す（測り終えて safety.Status.Water が Valid のとき）
func (m *Machine) UpdateWater(water temperature.MilliCelsius) {
	if m.state != Heating {
		return
	}
	if m.waterPending {
		m.waterPending = false
		m.warmWater = water > m.warmLimit()
		return
	}
	if water <= m.warmLimit() {
		m.warmWater = false
	}
}

// UpdateHolding safety.Status.HoldingWarning を毎ループ受け取り、保温中に警告が出たら 1 回だけ鳴らす
//
// 延長して警告が解けたら、次に警告が出たときにまた鳴らす
func (m *Machine) UpdateHolding(warning bool) Action {
	if m.state != Holding || !warning {
		m.warned = false
		return NoAction
	}
	if m.warned {
		return NoAction
	}
	m.warned = true
	return PlayWarning
}

// Stop 異常 f でヒーターを止め、利用者が確かめるまで Stopped にする
//
// buttonHeld には今のボタンの押下状態を渡す
// 押されていたら一度離されるまで確かめたとはみなさない（押している途中で止まった押下や、長押しの中止と重なった押下で、異常の表示を読まずに戻らないようにするため）
// すでに Stopped なら何もしない（最初の原因を表示し続ける）
func (m *Machine) Stop(f Fault, buttonHeld bool) Action {
	if m.state == Stopped {
		return NoAction
	}
	m.leave()
	m.state = Stopped
	m.fault = f
	m.armed = !buttonHeld
	return StopHeating | LightOff | PlayAlarm
}

// React safety の判定 st を受け取り、必要な出力と、この呼び出しで止めたか stopped を返す
//
// 止める理由があれば Stop で停止の画面にし（buttonHeld は今のボタンの押下状態）、
// 測り終えた回（measured）だけ検証済みの水温・酒温を UpdateWater・UpdateSake に渡す（85℃ などの誤った値で到達させないため）
// 最後に UpdateHolding へ保温の警告を渡す
// stopped はすでに Stopped だったときは false になる（止めたことを 1 回だけ記録するため）
func (m *Machine) React(st safety.Status, measured, buttonHeld bool, now time.Time) (action Action, stopped bool) {
	if st.Reason != safety.None {
		action |= m.Stop(Fault{Reason: st.Reason}, buttonHeld)
		stopped = action != NoAction
	}
	if measured && st.Water.Valid {
		m.UpdateWater(st.Water.Temp)
	}
	if measured && st.Sake.Valid {
		action |= m.UpdateSake(now, st.Sake.Temp)
	}
	return action | m.UpdateHolding(st.HoldingWarning), stopped
}

// warmLimit 湯が熱すぎると知らせる水温の境（これより高ければ知らせる）
//
// 保温で落ち着く水温より少し上にするので、保温のあと同じプリセットで加熱し直しても知らせない
func (m *Machine) warmLimit() temperature.MilliCelsius {
	return bath.WarmWaterLimit(m.Selected().Target)
}

// release 時刻 now にボタンが離された
func (m *Machine) release(now time.Time) Action {
	action := m.checkLongPress(now)
	// 加熱中に押し始め、押している間に保温へ移った押下は延長にしない（延長を頼んだつもりがないため）
	if action == NoAction && m.held && m.state == Holding && m.heldIn == Holding {
		action = ExtendHolding
	}
	m.held = false
	m.armed = true
	return action
}

// checkLongPress 時刻 now の時点で LongPress 以上押し続けていたら中止する
func (m *Machine) checkLongPress(now time.Time) Action {
	if !m.held || (m.state != Heating && m.state != Holding) || now.Sub(m.heldSince) < LongPress {
		return NoAction
	}
	return m.abort()
}

// abort 加熱・保温をやめて選択に戻る
//
// 押している途中のボタンは離すまで受け付けない
func (m *Machine) abort() Action {
	m.leave()
	m.state = Selecting
	m.armed = false
	return StopHeating | LightOff
}

// leave 加熱・保温のための記録を消す
func (m *Machine) leave() {
	m.held = false
	m.heatingAt = time.Time{}
	m.reachedAt = time.Time{}
	m.warned = false
	m.waterPending = false
	m.warmWater = false
}
