package bath

import (
	"math"
	"testing"
	"time"

	"github.com/tamachi-go/kandogo/internal/preset"
	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/timeprop"
)

const (
	// simAmbient 周囲の温度
	simAmbient = 20 * temperature.Degree
	// simResolution DS18B20 の分解能（1/16 ℃）の分母
	simResolution = 16
	// simStep 1 回に進める時間（Update を呼ぶ間隔）
	simStep = time.Second
	// simHold 到達後に保温を確かめる時間
	simHold = 30 * time.Minute
	// simLimit 到達を待つ上限
	//
	// safety の加熱時間の上限と同じ（PR #23 で 90 分になるので、この PR は #23 のあとにマージする前提）
	simLimit = 90 * time.Minute
	// microPerMilli MilliCelsius をマイクロ℃ にする倍率（1 秒ごとの小さな変化を切り捨てないため）
	microPerMilli = 1000
	// microPerDegree 1 ℃ のマイクロ℃
	microPerDegree = int64(temperature.Degree) * microPerMilli
	// microPerMilliJoule 熱量（mJ）を熱容量（J/K）で割ったときにマイクロ℃ にする倍率
	microPerMilliJoule = microPerDegree / 1000
	// hotTapWater 給湯器のお湯から始めるときの水温
	hotTapWater = 40 * temperature.Degree
	// maxOvershoot 酒温が目標を超えてよい量
	maxOvershoot = 1500 * temperature.MilliCelsius(1)
	// maxHoldDrop 保温中に酒温が目標を下回ってよい量
	maxHoldDrop = 500 * temperature.MilliCelsius(1)
	// detachAfter 到達してから水温プローブが湯から外れるまでの時間
	detachAfter = 10 * time.Minute
	// detachedSpan 水温プローブが外れたまま保温を続ける時間
	detachedSpan = time.Hour
	// detachedReading 湯から外れた水温プローブが読む温度（周囲の空気）
	detachedReading = simAmbient
	// maxDetachedSakeRise / maxDetachedWaterRise 水温プローブが外れたときに、酒温・水温が目標を超えてよい量
	//
	// sakeCutoff（3℃）で止めても、湯に溜まった熱で酒温はもう少し上がる（シミュレーションでは +3.3〜+3.8℃）
	// 熱モデルの定数の小さな違いで落ちないよう、酒温は 1℃ の余裕を見ている
	maxDetachedSakeRise  = 5 * temperature.Degree
	maxDetachedWaterRise = 7 * temperature.Degree
	// heaterLag ヒーターの遅れを試すときの時定数（フィルムヒーターとステンレスの壁を温めるのにかかる時間の見込み）
	heaterLag = 30 * time.Second
	// approachSpan 酒温が目標のこれだけ手前から届くまでの時間を、近づく速さとして測る
	approachSpan = temperature.Degree
	// stopBelow / stopFor 加熱の途中で止めて再開する試しの、止める酒温（目標からの手前）と止めておく時間
	//
	// 実測（熱燗）で止めて再開したときと同じ
	stopBelow = 800 * temperature.MilliCelsius(1)
	stopFor   = 18 * time.Second
	// maxSlowerAfterStop 止めて再開したときの近づく時間が、止めなかったときより長くなってよい量
	maxSlowerAfterStop = time.Minute
	// maxExtraOvershootAfterStop 止めて再開したときのオーバーシュートが、止めなかったときより大きくなってよい量
	//
	// 積分を残して続きから制御すれば、止めなかったときとほぼ同じになる（シミュレーションでは差は 0.03℃ 以内）
	maxExtraOvershootAfterStop = 200 * temperature.MilliCelsius(1)
)

// model 湯と酒の 2 つの熱容量からなる簡単な湯煎の熱モデルの定数
type model struct {
	// waterCapacity / sakeCapacity 熱容量（J/K）
	waterCapacity, sakeCapacity int64
	// heaterPower ヒーターのフル出力（mW）
	heaterPower int64
	// transfer 湯から酒タンポ越しに酒へ伝わる熱（mW/K）
	transfer int64
	// waterLoss / sakeLoss 周囲へ逃げる熱（mW/K）
	waterLoss, sakeLoss int64
	// probeLag DS18B20 の防水プローブが湯や酒の温度を追う時定数
	probeLag time.Duration
	// heaterLag ヒーターの熱が水マスの壁を通って湯に届くまでの時定数（0 なら遅れなし）
	heaterLag time.Duration
}

// nominal CLAUDE.md の目安に合わせた熱モデル
//
// 目安: 約 38W で湯 500ml＋酒 180ml を 20℃→55℃ に損失なしで約 45 分、熱容量の和 2950 J/K なら室温付近のフル出力で 38W / 2950 J/K ≒ 0.77℃/分
// 実測（室温付近で約 0.68℃/分、酒 20→30℃ に約 19 分・21→50℃ に約 60 分）よりこのモデルは少し速く、到達時間は約 17 分・約 54 分
// 実測との差はヒーターの熱の一部が湯に入らず外に逃げるためと考えられるが、実測に合わせて出力を約 33W にすると損失が多い組み合わせで 55℃ が simLimit に届かないので、
// 計算上の出力のままにする（オーバーシュート・保温・水温の上限の確かめ方は変えていない）
func nominal() model {
	return model{
		// 湯 500ml（4.18 J/(g・K)）＋ 水マス（ステンレス約 150g × 0.5 J/(g・K)）
		waterCapacity: 2150,
		// 酒 180ml（約 3.9 J/(g・K)）＋ 酒タンポ（アルミ約 100g × 0.9 J/(g・K)）
		sakeCapacity: 800,
		// 実測 約 45Ω の 24V 15W を 3 枚並列（約 15Ω・24V で約 1.6A）
		heaterPower: 38000,
		// 濡れる面積 約 0.017 m² × 自然対流の熱通過率 約 200 W/(m²・K)、酒温が水温を追う時定数は 800 / 3.5 ≒ 4 分
		transfer: 3500,
		// 湯面（蒸発を含む）と水マスの外壁、55℃ で約 14W
		waterLoss: 400,
		// 酒タンポの口と持ち手、55℃ で約 3.5W
		sakeLoss: 100,
		// 防水プローブのステンレス管越しに追う遅れ
		probeLag: 10 * time.Second,
	}
}

// measured 実測（heat-test12〜14 の CSV、水 500ml・酒 1 合）に当てはめた熱モデル
//
// 湯の熱容量は nominal と同じとし、ヒーターの出力率と水温・酒温の推移から残りを決めた（誤差は二乗平均で約 0.6℃）
// 周囲を 20〜21℃（ログの始めの水温・酒温）として当てはめたので、simAmbient（20℃）の周囲で使う前提
// フル出力で湯が上がる速さ（損失を除く）約 0.9℃/分、酒温が水温を追う時定数約 3.2 分、
// 酒の損失と伝熱の比は nominal の約 2.7 倍（目標 50℃ の保温で湯と酒の差が約 2.3℃ 要る。実測は約 2℃）
func measured() model {
	return model{
		waterCapacity: 2150,
		sakeCapacity:  637,
		heaterPower:   32200,
		transfer:      3290,
		waterLoss:     205,
		sakeLoss:      258,
		probeLag:      10 * time.Second,
	}
}

// plant 熱モデルに従う湯煎の状態（温度はマイクロ℃）
type plant struct {
	m           model
	water, sake int64
	// heater 湯に届いているヒーターの熱流（mW、時定数 heaterLag で出力率を追う）
	heater int64
	// waterProbe / sakeProbe プローブの温度（時定数 probeLag で追う）
	waterProbe, sakeProbe int64
}

// newPlant 熱モデル m で水温 water・酒温 sake から始める湯煎を返す（プローブはなじんでいる）
func newPlant(m model, water, sake temperature.MilliCelsius) *plant {
	w := int64(water) * microPerMilli
	s := int64(sake) * microPerMilli
	return &plant{m: m, water: w, sake: s, waterProbe: w, sakeProbe: s}
}

// step 出力率 duty で simStep だけ進める（時間比例の ON/OFF は周期で均した電力にする）
func (p *plant) step(duty timeprop.Permille) {
	sec := int64(simStep / time.Second)
	ambient := int64(simAmbient) * microPerMilli
	// 熱量（mJ）= 熱流（mW）× 秒、熱流 = コンダクタンス（mW/K）× 温度差
	commanded := p.m.heaterPower * int64(duty) / int64(timeprop.Full)
	// 遅れなし（heaterLag が simStep 未満）なら割る数 1 でそのまま追いつく
	p.heater += (commanded - p.heater) / max(int64(p.m.heaterLag/simStep), 1)
	heater := p.heater * sec
	transfer := p.m.transfer * (p.water - p.sake) / microPerDegree * sec
	waterLoss := p.m.waterLoss * (p.water - ambient) / microPerDegree * sec
	sakeLoss := p.m.sakeLoss * (p.sake - ambient) / microPerDegree * sec
	p.water += (heater - transfer - waterLoss) * microPerMilliJoule / p.m.waterCapacity
	p.sake += (transfer - sakeLoss) * microPerMilliJoule / p.m.sakeCapacity
	lag := int64(p.m.probeLag / simStep)
	p.waterProbe += (p.water - p.waterProbe) / lag
	p.sakeProbe += (p.sake - p.sakeProbe) / lag
}

// read プローブの温度を DS18B20 の分解能に切り捨てて返す
func read(probe int64) safety.Reading {
	ticks := probe * simResolution / microPerDegree
	return safety.Reading{Temp: milli(ticks * microPerDegree / simResolution), Valid: true}
}

// milli マイクロ℃ を MilliCelsius に切り捨てる（int32 に収まらない値は端に寄せる）
func milli(micro int64) temperature.MilliCelsius {
	return temperature.MilliCelsius(min(max(micro/microPerMilli, math.MinInt32), math.MaxInt32))
}

// simResult シミュレーションの結果
type simResult struct {
	// reached 酒温の読み取りが目標に届いた（届かなければ reachedAt・approach・holdMin は使わない）
	reached   bool
	reachedAt time.Duration
	// approach 酒温の読み取りが目標の approachSpan 手前になってから届くまでの時間（止めていた時間を含む）
	approach time.Duration
	// overshoot 実際の酒温が目標を超えたいちばん大きな量（加熱から保温の終わりまで）
	overshoot temperature.MilliCelsius
	// holdMin 到達してから simHold の間の実際の酒温のいちばん低い値
	holdMin temperature.MilliCelsius
	// holdEnd 到達から simHold 経ったときの実際の酒温（保温で落ち着く値）
	holdEnd temperature.MilliCelsius
	// maxWater 実際の水温のいちばん高い値
	maxWater temperature.MilliCelsius
	// near 酒温の読み取りが目標の approachSpan 手前になった（nearAt はそのときの時刻）
	near   bool
	nearAt time.Duration
}

// observe 時刻 at の読み取り in から、近づいたときと届いたときを記録する
func (r *simResult) observe(in Input, at time.Duration) {
	if !r.near && in.Sake.Temp >= in.Target-approachSpan {
		r.near = true
		r.nearAt = at
	}
	// ui.Machine と同じく、酒温の読み取りが目標以上になったら到達とする
	if !r.reached && in.Sake.Temp >= in.Target {
		r.reached = true
		r.reachedAt = at
		r.approach = at - r.nearAt
	}
}

// record 1 歩進めたあとの実際の温度を記録する
func (r *simResult) record(p *plant, target temperature.MilliCelsius) {
	actualSake := milli(p.sake)
	r.overshoot = max(r.overshoot, actualSake-target)
	r.maxWater = max(r.maxWater, milli(p.water))
	if r.reached {
		r.holdMin = min(r.holdMin, actualSake)
		r.holdEnd = actualSake
	}
}

// stop 加熱の途中で止めて再開する試し方（ゼロ値なら止めない）
type stop struct {
	// below 酒温の読み取りが目標のこれだけ手前になったら止める
	below temperature.MilliCelsius
	// span 止めておく時間
	span time.Duration
}

// stopper stop のとおりに 1 回止めて再開しながら、c の出力率を決める
type stopper struct {
	plan     stop
	stopped  bool
	resumeAt time.Duration
}

// duty 時刻 at の読み取り in で出す出力率を返す
//
// heater.Driver と同じく、止めている間は Update を呼ばずヒーターを切り、再開するときに Resume する
func (s *stopper) duty(c *Controller, in Input, at time.Duration) timeprop.Permille {
	if s.plan.span > 0 && !s.stopped && in.Sake.Temp >= in.Target-s.plan.below {
		s.stopped = true
		s.resumeAt = at + s.plan.span
	}
	if s.stopped && at < s.resumeAt {
		return timeprop.Off
	}
	if s.stopped && at == s.resumeAt {
		c.Resume()
	}
	return c.Update(in)
}

// simulate 熱モデル m で水温 water・酒温 sake から target まで温め、simLimit までに届いたら simHold だけ保温する
//
// s のとおりに途中で 1 回止めて再開する
func simulate(m model, water, sake, target temperature.MilliCelsius, s stop) simResult {
	var c Controller
	p := newPlant(m, water, sake)
	r := simResult{holdMin: target}
	st := stopper{plan: s}
	for at := time.Duration(0); at < simLimit || (r.reached && at < r.reachedAt+simHold); at += simStep {
		in := Input{Now: base().Add(at), Target: target, Water: read(p.waterProbe), Sake: read(p.sakeProbe)}
		r.observe(in, at)
		p.step(st.duty(&c, in, at))
		r.record(p, target)
	}
	return r
}

// mixed 熱モデル m で水温 water・酒温 sake の湯と酒の熱がなじんだときの温度（損失なし）
func mixed(m model, water, sake temperature.MilliCelsius) temperature.MilliCelsius {
	heat := m.waterCapacity*int64(water) + m.sakeCapacity*int64(sake)
	return milli(heat * microPerMilli / (m.waterCapacity + m.sakeCapacity))
}

// checkSimulation r が simLimit までの到達・オーバーシュート・保温・水温の上限を満たすか確かめる
func checkSimulation(t *testing.T, r simResult, target temperature.MilliCelsius) {
	t.Helper()

	if !r.reached {
		t.Fatalf("did not reach %v within %v", target, simLimit)
	}
	t.Logf("reached in %v, overshoot %v, hold min %v, hold end %v, max water %v",
		r.reachedAt, r.overshoot, r.holdMin, r.holdEnd, r.maxWater)
	if r.overshoot > maxOvershoot {
		t.Errorf("overshoot = %v, want <= %v", r.overshoot, maxOvershoot)
	}
	if r.holdMin < target-maxHoldDrop {
		t.Errorf("hold min = %v, want >= %v", r.holdMin, target-maxHoldDrop)
	}
	if r.holdEnd < target || r.holdEnd > target+maxOvershoot {
		t.Errorf("hold end = %v, want within [%v, %v]", r.holdEnd, target, target+maxOvershoot)
	}
	if r.maxWater > waterCeiling {
		t.Errorf("max water = %v, want <= %v", r.maxWater, waterCeiling)
	}
}

// start 加熱を始めるときの水温と酒温
type start struct {
	name        string
	water, sake temperature.MilliCelsius
}

// starts シミュレーションで試す始め方
func starts() []start {
	return []start{
		{name: "cold", water: simAmbient, sake: simAmbient},
		// 給湯器のお湯から始めても酒は室温のまま
		{name: "hot tap water", water: hotTapWater, sake: simAmbient},
	}
}

func TestSimulatePresets(t *testing.T) {
	t.Parallel()

	for _, s := range starts() {
		for _, ps := range preset.All() {
			// 湯の熱だけで目標を超えてしまう組み合わせは、ヒーターを切っても冷やせないので除く
			if mixed(nominal(), s.water, s.sake) > ps.Target {
				continue
			}
			t.Run(s.name+"/"+ps.Name, func(t *testing.T) {
				t.Parallel()

				checkSimulation(t, simulate(nominal(), s.water, s.sake, ps.Target, stop{}), ps.Target)
			})
		}
	}
}

// TestSimulateRobustness 熱モデルが想定からずれても、目標に届いてオーバーシュートせず保温できるか確かめる（定数は実機で調整する前の推定なので）
//
// 到達時間はログに出す（safety の加熱時間の上限 simLimit に収まるかも確かめる）
func TestSimulateRobustness(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		modify func(m *model)
	}{
		{name: "slow transfer", modify: func(m *model) { m.transfer /= 2 }},
		{name: "fast transfer", modify: func(m *model) { m.transfer *= 2 }},
		{name: "small water loss", modify: func(m *model) { m.waterLoss /= 2 }},
		// 酒の損失と伝熱の比が想定の 2 倍・3 倍（比例だけでは酒温が目標の手前で止まる）
		{name: "sake loss x2", modify: func(m *model) { m.sakeLoss *= 2 }},
		{name: "sake loss x3", modify: func(m *model) { m.sakeLoss *= 3 }},
		{name: "slow transfer and sake loss x1.5", modify: func(m *model) {
			m.transfer /= 2
			m.sakeLoss = m.sakeLoss * 3 / 2
		}},
		{name: "slow probe", modify: func(m *model) { m.probeLag *= 3 }},
		{name: "heater lag", modify: func(m *model) { m.heaterLag = heaterLag }},
	}
	targets := []temperature.MilliCelsius{45 * temperature.Degree, 55 * temperature.Degree}
	for _, tt := range tests {
		for _, s := range starts() {
			for _, target := range targets {
				t.Run(tt.name+"/"+s.name+"/"+target.String(), func(t *testing.T) {
					t.Parallel()

					m := nominal()
					tt.modify(&m)
					checkSimulation(t, simulate(m, s.water, s.sake, target, stop{}), target)
				})
			}
		}
	}
}

// TestSimulateStopAndResume 目標の手前で止めてすぐ再開しても、止めなかったときと同じくらいの速さで届き、オーバーシュートしないか確かめる
//
// 再開のたびに積分を消すと、湯と酒から逃げる熱を補う分を覚え直すまで酒温が目標の手前で止まる（実測で約 14 分）
func TestSimulateStopAndResume(t *testing.T) {
	t.Parallel()

	models := []struct {
		name string
		m    model
	}{
		{name: "nominal", m: nominal()},
		{name: "measured", m: measured()},
	}
	for _, md := range models {
		for _, ps := range preset.All() {
			t.Run(md.name+"/"+ps.Name, func(t *testing.T) {
				t.Parallel()

				straight := simulate(md.m, simAmbient, simAmbient, ps.Target, stop{})
				resumed := simulate(md.m, simAmbient, simAmbient, ps.Target, stop{below: stopBelow, span: stopFor})
				checkSimulation(t, resumed, ps.Target)
				t.Logf("approach from %v below: straight %v, stopped and resumed %v",
					approachSpan, straight.approach, resumed.approach)
				if resumed.approach > straight.approach+maxSlowerAfterStop {
					t.Errorf("approach after resume = %v, want <= %v (straight %v + %v)",
						resumed.approach, straight.approach+maxSlowerAfterStop, straight.approach, maxSlowerAfterStop)
				}
				if resumed.overshoot > straight.overshoot+maxExtraOvershootAfterStop {
					t.Errorf("overshoot after resume = %v, want <= %v (straight %v + %v)",
						resumed.overshoot, straight.overshoot+maxExtraOvershootAfterStop, straight.overshoot,
						maxExtraOvershootAfterStop)
				}
			})
		}
	}
}

// detachedResult 水温プローブが外れたときのシミュレーションの結果
type detachedResult struct {
	// reached 外れる前に目標に届いた（届かなければほかは使わない）
	reached bool
	// maxSake / maxWater 外れてからの実際の酒温・水温のいちばん高い値
	maxSake, maxWater temperature.MilliCelsius
}

// simulateDetached 熱モデル m で給湯器のお湯から target まで温め、到達の detachAfter 後に水温プローブが湯から外れて
// detachedReading を読み続けたまま detachedSpan だけ保温する
func simulateDetached(m model, target temperature.MilliCelsius) detachedResult {
	var c Controller
	p := newPlant(m, hotTapWater, simAmbient)
	var r detachedResult
	var reachedAt time.Duration
	for at := time.Duration(0); at < simLimit || (r.reached && at < reachedAt+detachAfter+detachedSpan); at += simStep {
		in := Input{Now: base().Add(at), Target: target, Water: read(p.waterProbe), Sake: read(p.sakeProbe)}
		if !r.reached && in.Sake.Temp >= target {
			r.reached = true
			reachedAt = at
		}
		detached := r.reached && at >= reachedAt+detachAfter
		if detached {
			in.Water = safety.Reading{Temp: detachedReading, Valid: true}
		}
		p.step(c.Update(in))
		if detached {
			r.maxSake = max(r.maxSake, milli(p.sake))
			r.maxWater = max(r.maxWater, milli(p.water))
		}
	}
	return r
}

// TestSimulateDetachedWaterProbe 保温中に水温プローブが湯から外れて低く読め続けても、sakeCutoff で酒温と水温が上がりすぎないか確かめる
//
// 保温中は safety の「上がらない」判定が効かないので、出力が Full に張り付くのを止めるのは bath の sakeCutoff だけ
func TestSimulateDetachedWaterProbe(t *testing.T) {
	t.Parallel()

	for _, ps := range preset.All() {
		if mixed(nominal(), hotTapWater, simAmbient) > ps.Target {
			continue
		}
		t.Run(ps.Name, func(t *testing.T) {
			t.Parallel()

			r := simulateDetached(nominal(), ps.Target)
			if !r.reached {
				t.Fatalf("did not reach %v within %v", ps.Target, simLimit)
			}
			t.Logf("after detached: max sake %v, max water %v", r.maxSake, r.maxWater)
			if r.maxSake >= ps.Target+maxDetachedSakeRise {
				t.Errorf("max sake = %v, want < %v", r.maxSake, ps.Target+maxDetachedSakeRise)
			}
			if r.maxWater >= ps.Target+maxDetachedWaterRise {
				t.Errorf("max water = %v, want < %v", r.maxWater, ps.Target+maxDetachedWaterRise)
			}
		})
	}
}
