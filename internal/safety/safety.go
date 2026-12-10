// Package safety ヒーターを止めるべき異常（センサー異常・水温の上限・空焚き・ヒーター断線・加熱や保温の時間の超過）を判定する
//
// ヒーターは PTC ではなく空焚きでは際限なく温度が上がるので、温度ヒューズ（99℃）より手前でソフトウェアでも止める
// しきい値は docs/control.md の熱量の目安（約 38W・湯約 700ml・フル出力で水温が室温付近で約 0.68℃/分、50℃ 付近で約 0.38℃/分）から決め、「上がらない」の判定は実機の実測で調整した
// 時刻は引数で受け取るので machine に依存せずホストでテストできる
//
// 設計上の限界: 判定は水温プローブの値だけが頼りなので、プローブが湯から外れている・湯面がヒーターより下にあると、
// ヒーター面が熱くなっても上昇率も上限も効かない
// そのときの最後の砦は温度ヒューズ（99℃）で、ヒーター面か容器に熱的に密着させてあることが前提
package safety

import (
	"time"

	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/thermometer"
	"github.com/tamachi-go/kandogo/internal/timeprop"
)

const (
	// waterLimit この水温以上で止める
	//
	// 燗の最高（飛びきり燗 55℃）を狙う湯でも届かない高さで、温度ヒューズ（99℃）より十分手前
	waterLimit = 80 * temperature.Degree
	// maxHeatingTime 加熱を始めてから目標に届くまでの上限
	//
	// 20℃→55℃ で損失なしでも約 58 分（docs/control.md の熱量の目安）の約 1.5 倍
	// シミュレーション（実測に当てはめた熱モデル）では冷えた状態から 55℃ まで約 78 分かかるため 60 分では正常な加熱を止めてしまう
	// 実機でも室温約 22℃・冷えた状態（約 20℃）から 55℃ まで約 79 分でシミュレーションと合ったので、90 分のまま据え置く
	// 伝熱が遅い・損失が多い・室温が低い組み合わせでは 91〜143 分かかり、この上限で止まるものがある
	// 空焚き・上限温度・上がらない判定は別にあるので、これは最後の歯止めとして長めにとる
	maxHeatingTime = 90 * time.Minute
	// maxHoldingTime 延長しないときに保温を続けてよい上限
	//
	// 保温中も蒸発で湯が減り続け、放っておくと湯面がヒーターより下がって空焚きに近づくため
	maxHoldingTime = 2 * time.Hour
	// holdingExtension ExtendHolding 1 回で延ばす保温の上限
	holdingExtension = 30 * time.Minute
	// maxHoldingTotal 延長を含めた保温の上限の最大
	//
	// 延長を繰り返しても、湯が減り続けるのを放っておけないため
	maxHoldingTotal = 3 * time.Hour
	// holdingWarnBefore 保温の残り時間がこれ以下になったら知らせる（延長するか決めてもらうため）
	holdingWarnBefore = 5 * time.Minute
	// maxElapsedPerUpdate 1 回の Update で数える経過時間の上限
	//
	// 判定に使ういちばん長い時間（maxHoldingTotal）あれば、時刻が大きく飛んでも止める側に倒れる
	// それ以上は数えず、足し続けて int64 が溢れて負に回り込むのを防ぐ
	maxElapsedPerUpdate = maxHoldingTotal
)

// Phase 呼び出し側の運転の段階
type Phase int

const (
	// Idle ヒーターを使わない（プリセットを選んでいる）
	//
	// 湯を足す・プローブを付け替えるなど人の操作で値が跳ぶので、止める判定はせず値を追うだけにする
	Idle Phase = iota
	// Heating 加熱を始めてから目標に届くまで（加熱時間の上限と「上がらない」をここだけで判定する）
	Heating
	// Holding 目標に届いて保温している（出力を絞るので「上がらない」は判定せず、保温時間の上限を判定する）
	//
	// 保温時間の上限は ExtendHolding で延ばせる
	Holding
)

// known p が定義済みの段階か
func (p Phase) known() bool {
	return p >= Idle && p <= Holding
}

// Reason ヒーターを止めた理由
type Reason int

const (
	// None 止めていない
	None Reason = iota
	// WaterSensorFault 水温が読めない・値が跳んだ状態が続いた
	WaterSensorFault
	// SakeSensorFault 酒温が読めない・値が跳んだ状態が続いた
	SakeSensorFault
	// WaterTooHot 水温が上限に達した
	WaterTooHot
	// RisingTooFast 水温の上がり方が急すぎる（空焚き・湯が少なすぎる）
	RisingTooFast
	// NotRising 高い出力で加熱しても水温が上がらない（ヒーターの断線・接触不良）
	NotRising
	// HeatingTimeout 加熱時間が上限に達した
	HeatingTimeout
	// HoldingTimeout 保温時間が上限（延長を含む）に達した
	HoldingTimeout
)

// String 止めた理由を人が読める形で返す
func (r Reason) String() string {
	switch r {
	case None:
		return "none"
	case WaterSensorFault:
		return "water sensor fault"
	case SakeSensorFault:
		return "sake sensor fault"
	case WaterTooHot:
		return "water too hot"
	case RisingTooFast:
		return "rising too fast"
	case NotRising:
		return "not rising"
	case HeatingTimeout:
		return "heating timeout"
	case HoldingTimeout:
		return "holding timeout"
	default:
		return "unknown"
	}
}

// Input Update に渡す、その時点の状況
type Input struct {
	Now   time.Time
	Phase Phase
	// Duty 実際にゲートを動かしている出力率（HeatAllowed が false でゲートを止めている間は timeprop.Off を渡す）
	//
	// 上げた出力率は次の周期から使われるので、SetDuty に渡した値ではなく timeprop.Controller.Current を渡す
	Duty timeprop.Permille
	// Measured 前回の Update のあとに測り終えたか（false なら Water と Sake は見ない）
	Measured bool
	Water    thermometer.Result
	Sake     thermometer.Result
}

// Reading 判定に使えた温度 1 つ
type Reading struct {
	Temp temperature.MilliCelsius
	// Valid 最後の読み取りが使えたか（false なら Temp は使わない）
	Valid bool
}

// Status Update の判定結果
type Status struct {
	// Reason None 以外なら止めていて、Reset するまでそのまま
	Reason Reason
	// HeatAllowed この周期でヒーターを ON にしてよいか
	//
	// 止めていなくても、Idle のときと最後の読み取りが使えなかったときは false にする
	HeatAllowed bool
	// Water / Sake 読めなかった値と跳んだ値を除いた水温・酒温
	//
	// 目標への到達（ui.Machine.React）にはこの Sake を渡す前提（85℃ などの誤った値で到達させないため）
	Water Reading
	Sake  Reading
	// HoldingLeft 保温を止めるまでの残り時間（保温中で止めていないときだけ 0 より大きい）
	HoldingLeft time.Duration
	// HoldingWarning 保温の残り時間が holdingWarnBefore 以下になった（延長を促すため）
	HoldingWarning bool
	// CanExtend 今 ExtendHolding を呼べば延ばせる（保温中で止めておらず、延長が maxHoldingTotal に達していない）
	CanExtend bool
}

// Monitor 入力を追いかけてヒーターを止めるべきか判定する
//
// 一度止めたら、利用者が確かめて呼び出し側が Reset を呼ぶまで止めたままにする（勝手に復帰しない）
// 時刻が戻った分は経過時間に数えず、進んだ分はそのまま数える（タイムアウトやセンサー異常が遅れない側に倒す）
// ゼロ値ですぐ使える
// 排他しないので goroutine 間で共有しない
type Monitor struct {
	reason Reason
	// phase 最後の Update で渡された段階
	phase Phase
	// started 一度でも Update を呼んだ
	started bool
	lastNow time.Time
	// uptime 戻らない経過時間（上昇率のサンプルの時刻に使う）
	uptime      time.Duration
	heatingTime time.Duration
	holdingTime time.Duration
	// holdingExtra ExtendHolding で延ばした保温の上限
	holdingExtra time.Duration
	water        probe
	sake         probe
	rise         riseWindow
	stall        stallCheck
}

// Update in を取り込み、ヒーターを止めるべきかと、今の周期で ON にしてよいかを返す
//
// 読み取りが来ないことも異常として扱うため、測り終えていないループでも毎回呼ぶ
// 止めたあとも読み取りは追い続け、Status の Water と Sake は更新する
// 範囲外の Phase は呼び出し側の変換の誤りとみなし、いちばん厳しく判定する Heating として扱ったうえで HeatAllowed を false にする
func (m *Monitor) Update(in Input) Status {
	known := in.Phase.known()
	if !known {
		in.Phase = Heating
	}
	elapsed := m.advance(in.Now)
	m.phase = in.Phase
	m.observe(in, elapsed)
	st := Status{Reason: m.reason, Water: m.water.reading(), Sake: m.sake.reading()}
	if m.reason != None {
		return st
	}
	if in.Phase == Idle {
		m.clearRun()
		return st
	}

	m.reason = m.judge(m.track(in, elapsed))
	st.Reason = m.reason
	st.HeatAllowed = known && m.reason == None && m.water.usable() && m.sake.usable()
	if in.Phase == Holding && m.reason == None {
		st.HoldingLeft = m.holdingLimit() - m.holdingTime
		st.HoldingWarning = st.HoldingLeft <= holdingWarnBefore
		st.CanExtend = m.canExtend()
	}
	return st
}

// ExtendHolding 保温の上限を holdingExtension 延ばし、延ばせたら true を返す
//
// 経過した保温時間はそのままで、上限だけを足す
// 延長を含めた上限は maxHoldingTotal までで、超える分は切り詰める（すでに maxHoldingTotal なら false）
// 今の定数では holdingExtension が maxHoldingTotal-maxHoldingTime を割り切るので切り詰めは起きず、定数を変えたときのために残している
// 最後の Update が保温中でないときと、止めているときは何もせず false を返す
func (m *Monitor) ExtendHolding() bool {
	if m.phase != Holding || m.reason != None || !m.canExtend() {
		return false
	}
	m.holdingExtra = min(m.holdingExtra+holdingExtension, maxHoldingTotal-maxHoldingTime)
	return true
}

// Reset 止めた状態を解き、最初から判定し直す
//
// 利用者が異常を確かめたあとに、Idle に戻してから呼ぶ
// 加熱時間や値の跳びの基準も消すので、加熱中に呼ぶと加熱時間を最初から数え直すことになる
func (m *Monitor) Reset() {
	*m = Monitor{}
}

// advance 時刻 now までに進んだ時間を返す（戻ったときは 0、大きく飛んだときは maxElapsedPerUpdate）
func (m *Monitor) advance(now time.Time) time.Duration {
	var elapsed time.Duration
	if m.started {
		elapsed = min(max(now.Sub(m.lastNow), 0), maxElapsedPerUpdate)
	}
	// 戻ったときも now に合わせ、そこから進んだ分を数える
	m.started = true
	m.lastNow = now
	m.uptime += elapsed
	return elapsed
}

// observe elapsed だけ進んだ時間と、測り終えていれば in の読み取りを取り込む
func (m *Monitor) observe(in Input, elapsed time.Duration) {
	m.water.wait(elapsed)
	m.sake.wait(elapsed)
	if !in.Measured {
		return
	}
	active := in.Phase != Idle
	if m.water.observe(in.Water, active) && active {
		m.rise.add(m.uptime, m.water.temp)
	}
	m.sake.observe(in.Sake, active)
}

// clearRun 加熱・保温ごとに数えるもの（上昇率・上がらない・加熱と保温の時間・延長）を消す
func (m *Monitor) clearRun() {
	m.rise = riseWindow{}
	m.stall = stallCheck{}
	m.heatingTime = 0
	m.holdingTime = 0
	m.holdingExtra = 0
}

// track 加熱中・保温中に elapsed だけ進んだ時間を数え、上がらないと判定したら true を返す
func (m *Monitor) track(in Input, elapsed time.Duration) bool {
	heating := in.Phase == Heating
	// 上限で頭打ちにして、足し続けても溢れないようにする
	if heating {
		m.heatingTime = min(m.heatingTime+elapsed, maxHeatingTime)
	} else {
		m.holdingTime = min(m.holdingTime+elapsed, m.holdingLimit())
	}
	return m.stall.update(elapsed, heating, in.Duty, m.water)
}

// canExtend 延長がまだ maxHoldingTotal に達していないか
func (m *Monitor) canExtend() bool {
	return m.holdingLimit() < maxHoldingTotal
}

// holdingLimit 延長を含めた保温の上限
func (m *Monitor) holdingLimit() time.Duration {
	return maxHoldingTime + m.holdingExtra
}

// judge 今の状態から止める理由を返す（複数あるときはセンサーを最優先に、上の順で 1 つ）
func (m *Monitor) judge(stalled bool) Reason {
	switch {
	case m.water.faulty():
		return WaterSensorFault
	case m.sake.faulty():
		return SakeSensorFault
	case m.water.hasTemp && m.water.temp >= waterLimit:
		return WaterTooHot
	case m.rise.tooFast():
		return RisingTooFast
	case stalled:
		return NotRising
	case m.heatingTime >= maxHeatingTime:
		return HeatingTimeout
	case m.holdingTime >= m.holdingLimit():
		return HoldingTimeout
	default:
		return None
	}
}
