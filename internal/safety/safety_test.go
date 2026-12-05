package safety

import (
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/thermometer"
	"github.com/tamachi-go/kandogo/internal/timeprop"
)

const (
	// testStep Update を呼ぶ間隔（cmd/kandogo の測る間隔と同じ）
	testStep = time.Second
	// roomTemp 加熱前の水温・酒温
	roomTemp = 20 * temperature.Degree
	// lowDuty stallMinDuty 未満の出力率（目標付近で絞っているとき）
	lowDuty = stallMinDuty - 1
	// fieldPartialDuty 熱燗で水温の目標の近くに出ていた出力率（実測）
	fieldPartialDuty timeprop.Permille = 819
	// ditherBelowFull Full の少し下で揺れているときの出力率（stallMinDuty 以上）
	ditherBelowFull timeprop.Permille = 960
)

var errRead = errors.New("crc mismatch")

// base テストの時刻の起点（値に意味はない）
func base() time.Time {
	return time.Date(2026, time.November, 19, 0, 0, 0, 0, time.UTC)
}

// constant いつでも t を返す水温
func constant(t temperature.MilliCelsius) func(time.Duration) temperature.MilliCelsius {
	return func(time.Duration) temperature.MilliCelsius { return t }
}

// ramp roomTemp から span ごとに rise ずつ一定の速さで上がる水温
//
// int32 に収まらないほど上がったら上限に張り付かせる（テストではそこまで動かさない）
func ramp(rise temperature.MilliCelsius, span time.Duration) func(time.Duration) temperature.MilliCelsius {
	return func(elapsed time.Duration) temperature.MilliCelsius {
		v := int64(roomTemp) + int64(rise)*int64(elapsed)/int64(span)
		if v < math.MinInt32 || v > math.MaxInt32 {
			return math.MaxInt32
		}
		return temperature.MilliCelsius(v)
	}
}

func valid(t temperature.MilliCelsius) thermometer.Result {
	return thermometer.Result{Temp: t}
}

// measured 時刻 now に水温 water・酒温 roomTemp を測り終えた Input
func measured(now time.Time, phase Phase, duty timeprop.Permille, water temperature.MilliCelsius) Input {
	return Input{Now: now, Phase: phase, Duty: duty, Measured: true, Water: valid(water), Sake: valid(roomTemp)}
}

func run(m *Monitor, start time.Time, span time.Duration, phase Phase, duty timeprop.Permille,
	water func(time.Duration) temperature.MilliCelsius,
) Status {
	return runDuty(m, start, span, phase, func(time.Duration) timeprop.Permille { return duty }, water)
}

// runDuty start から testStep ごとに span ちょうどまで（両端を含む）Update を呼び、最後の Status を返す
//
// 出力率と水温は start からの経過時間を duty と water に渡して決め、酒温は roomTemp にする
func runDuty(m *Monitor, start time.Time, span time.Duration, phase Phase,
	duty func(time.Duration) timeprop.Permille, water func(time.Duration) temperature.MilliCelsius,
) Status {
	var st Status
	for at := time.Duration(0); at <= span; at += testStep {
		st = m.Update(measured(start.Add(at), phase, duty(at), water(at)))
	}
	return st
}

func TestReasonString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		reason Reason
		want   string
	}{
		{reason: None, want: "none"},
		{reason: WaterSensorFault, want: "water sensor fault"},
		{reason: SakeSensorFault, want: "sake sensor fault"},
		{reason: WaterTooHot, want: "water too hot"},
		{reason: RisingTooFast, want: "rising too fast"},
		{reason: NotRising, want: "not rising"},
		{reason: HeatingTimeout, want: "heating timeout"},
		{reason: HoldingTimeout, want: "holding timeout"},
		{reason: HoldingTimeout + 1, want: "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			if got := tt.reason.String(); got != tt.want {
				t.Errorf("Reason(%d).String() = %q, want %q", tt.reason, got, tt.want)
			}
		})
	}
}

func TestReadFailures(t *testing.T) {
	t.Parallel()

	failed := thermometer.Result{Err: errRead}
	// jumped roomTemp から maxStep を超えて跳んだ値（DS18B20 の電源投入時の 85℃ など）
	jumped := valid(roomTemp + maxStep + 1)
	// edge roomTemp からちょうど maxStep 離れた値（跳びとはみなさない）
	edge := valid(roomTemp + maxStep)
	tests := []struct {
		name  string
		phase Phase
		// water / sake 正常に 1 回読んだあとに続く読み取り
		water []thermometer.Result
		sake  []thermometer.Result
		want  Reason
		// wantAllowed 最後の Update で ON にしてよいか
		wantAllowed bool
	}{
		{
			name: "one error does not stop", phase: Heating,
			water: []thermometer.Result{failed},
			want:  None, wantAllowed: false,
		},
		{
			name: "recovers after one error", phase: Heating,
			water: []thermometer.Result{failed, valid(roomTemp)},
			want:  None, wantAllowed: true,
		},
		{
			name: "one sake error does not stop", phase: Heating,
			sake: []thermometer.Result{failed},
			want: None, wantAllowed: false,
		},
		{
			name: "one sake error while holding", phase: Holding,
			sake: []thermometer.Result{failed},
			want: None, wantAllowed: false,
		},
		{
			name: "single sake jump is ignored", phase: Heating,
			sake: []thermometer.Result{jumped},
			want: None, wantAllowed: false,
		},
		{
			name: "recovers after one sake error", phase: Heating,
			sake: []thermometer.Result{failed, valid(roomTemp)},
			want: None, wantAllowed: true,
		},
		{
			name: "water errors just below limit", phase: Heating,
			water: []thermometer.Result{failed, failed},
			want:  None, wantAllowed: false,
		},
		{
			name: "water errors at limit", phase: Heating,
			water: []thermometer.Result{failed, failed, failed},
			want:  WaterSensorFault, wantAllowed: false,
		},
		{
			name: "sake errors at limit", phase: Holding,
			sake: []thermometer.Result{failed, failed, failed},
			want: SakeSensorFault, wantAllowed: false,
		},
		{
			name: "errors not consecutive", phase: Heating,
			water: []thermometer.Result{failed, failed, valid(roomTemp), failed, failed},
			want:  None, wantAllowed: false,
		},
		{
			name: "single jump is ignored", phase: Heating,
			water: []thermometer.Result{jumped},
			want:  None, wantAllowed: false,
		},
		{
			name: "single jump then normal", phase: Heating,
			water: []thermometer.Result{jumped, valid(roomTemp)},
			want:  None, wantAllowed: true,
		},
		{
			name: "jump of exactly max step is accepted", phase: Heating,
			water: []thermometer.Result{edge},
			want:  None, wantAllowed: true,
		},
		{
			name: "jumps at limit", phase: Heating,
			water: []thermometer.Result{jumped, jumped, jumped},
			want:  WaterSensorFault, wantAllowed: false,
		},
		{
			name: "mixed errors and jumps at limit", phase: Heating,
			sake: []thermometer.Result{failed, jumped, failed},
			want: SakeSensorFault, wantAllowed: false,
		},
		{
			name: "idle does not stop on errors", phase: Idle,
			water: []thermometer.Result{failed, failed, failed, failed},
			want:  None, wantAllowed: false,
		},
		{
			name: "idle accepts jumps", phase: Idle,
			water: []thermometer.Result{jumped, jumped, jumped, jumped},
			want:  None, wantAllowed: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			now := base()
			m.Update(measured(now, tt.phase, timeprop.Full, roomTemp))
			var st Status
			for i := range max(len(tt.water), len(tt.sake)) {
				now = now.Add(testStep)
				in := measured(now, tt.phase, timeprop.Full, roomTemp)
				if i < len(tt.water) {
					in.Water = tt.water[i]
				}
				if i < len(tt.sake) {
					in.Sake = tt.sake[i]
				}
				st = m.Update(in)
			}
			if st.Reason != tt.want || st.HeatAllowed != tt.wantAllowed {
				t.Errorf("Update() = %+v, want {Reason:%v HeatAllowed:%v}", st, tt.want, tt.wantAllowed)
			}
		})
	}
}

func TestErrorsInIdleStopWhenHeatingStarts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		failures int
		want     Reason
	}{
		{name: "below limit", failures: maxConsecutiveFailures - 1, want: None},
		{name: "at limit", failures: maxConsecutiveFailures, want: WaterSensorFault},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			now := base()
			m.Update(measured(now, Idle, timeprop.Off, roomTemp))
			for range tt.failures {
				now = now.Add(testStep)
				in := measured(now, Idle, timeprop.Off, roomTemp)
				in.Water = thermometer.Result{Err: errRead}
				m.Update(in)
			}
			now = now.Add(testStep)
			st := m.Update(Input{Now: now, Phase: Heating, Duty: timeprop.Full})
			if st.Reason != tt.want {
				t.Errorf("Update() reason = %v, want %v", st.Reason, tt.want)
			}
		})
	}
}

func TestSensorTimeout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		silence time.Duration
		want    Reason
	}{
		{name: "just below timeout", silence: sensorTimeout - time.Millisecond, want: None},
		{name: "at timeout", silence: sensorTimeout, want: WaterSensorFault},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			m.Update(measured(base(), Heating, timeprop.Full, roomTemp))
			st := m.Update(Input{Now: base().Add(tt.silence), Phase: Heating, Duty: timeprop.Full})
			if st.Reason != tt.want {
				t.Errorf("Update() reason = %v, want %v", st.Reason, tt.want)
			}
		})
	}
}

func TestNoReadingYet(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		phase Phase
		// silence 最初の Update から測り終えないまま経った時間
		silence     time.Duration
		want        Reason
		wantAllowed bool
	}{
		{name: "heating before first reading", phase: Heating, silence: testStep, want: None, wantAllowed: false},
		{
			name: "heating never read", phase: Heating, silence: sensorTimeout, want: WaterSensorFault, wantAllowed: false,
		},
		{name: "idle never read", phase: Idle, silence: sensorTimeout, want: None, wantAllowed: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			m.Update(Input{Now: base(), Phase: tt.phase, Duty: timeprop.Full})
			st := m.Update(Input{Now: base().Add(tt.silence), Phase: tt.phase, Duty: timeprop.Full})
			if st.Reason != tt.want || st.HeatAllowed != tt.wantAllowed {
				t.Errorf("Update() = %+v, want {Reason:%v HeatAllowed:%v}", st, tt.want, tt.wantAllowed)
			}
		})
	}
}

func TestWaterLimit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		phase Phase
		water temperature.MilliCelsius
		want  Reason
	}{
		{name: "just below limit", phase: Heating, water: waterLimit - 1, want: None},
		{name: "at limit while heating", phase: Heating, water: waterLimit, want: WaterTooHot},
		{name: "at limit while holding", phase: Holding, water: waterLimit, want: WaterTooHot},
		{name: "idle is not judged", phase: Idle, water: waterLimit + 10*temperature.Degree, want: None},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			st := m.Update(measured(base(), tt.phase, timeprop.Off, tt.water))
			if st.Reason != tt.want {
				t.Errorf("Update() reason = %v, want %v", st.Reason, tt.want)
			}
		})
	}
}

func TestRisingTooFast(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		phase Phase
		duty  timeprop.Permille
		// perMinute 1 分あたりの水温の上昇
		perMinute temperature.MilliCelsius
		span      time.Duration
		want      Reason
	}{
		{
			name: "normal full power", phase: Heating, duty: timeprop.Full,
			perMinute: temperature.Degree, span: 30 * time.Minute, want: None,
		},
		{
			name: "just below limit", phase: Heating, duty: timeprop.Full,
			perMinute: fastRisePerMinute - 1, span: 10 * time.Minute, want: None,
		},
		{
			name: "at limit", phase: Heating, duty: timeprop.Full,
			perMinute: fastRisePerMinute, span: riseWindowSpan, want: RisingTooFast,
		},
		{
			name: "below min span", phase: Heating, duty: timeprop.Full,
			perMinute: fastRisePerMinute, span: riseMinSpan - testStep, want: None,
		},
		{
			name: "at min span before window fills", phase: Heating, duty: timeprop.Full,
			perMinute: fastRisePerMinute, span: riseMinSpan, want: RisingTooFast,
		},
		{
			name: "just below limit at min span", phase: Heating, duty: timeprop.Full,
			perMinute: fastRisePerMinute - 1, span: riseMinSpan, want: None,
		},
		{
			name: "while holding", phase: Holding, duty: lowDuty,
			perMinute: fastRisePerMinute, span: riseWindowSpan, want: RisingTooFast,
		},
		{
			name: "idle is not judged", phase: Idle, duty: timeprop.Off,
			perMinute: fastRisePerMinute, span: 2 * riseWindowSpan, want: None,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			st := run(&m, base(), tt.span, tt.phase, tt.duty, ramp(tt.perMinute, time.Minute))
			if st.Reason != tt.want {
				t.Errorf("after %v at %v/min: reason = %v, want %v", tt.span, tt.perMinute, st.Reason, tt.want)
			}
		})
	}
}

func TestRiseWindowStartsAfterIdle(t *testing.T) {
	t.Parallel()

	// 一度加熱をやめ、Idle の間に湯を足して水温が跳んでも、前の加熱中の値と比べて上昇率を判定しない
	var m Monitor
	run(&m, base(), riseWindowSpan, Heating, timeprop.Full, constant(roomTemp))
	start := base().Add(riseWindowSpan + testStep)
	hot := roomTemp + 30*temperature.Degree
	m.Update(measured(start, Idle, timeprop.Off, hot))
	st := run(&m, start.Add(testStep), riseWindowSpan, Heating, timeprop.Full, constant(hot))
	if st.Reason != None {
		t.Errorf("reason = %v, want %v", st.Reason, None)
	}
}

func TestNotRising(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		phase Phase
		duty  timeprop.Permille
		// rise stallWindow の間の水温の上昇
		rise temperature.MilliCelsius
		span time.Duration
		want Reason
	}{
		{
			name: "just below min rise", phase: Heating, duty: timeprop.Full,
			rise: stallMinRise - 1, span: stallWindow, want: NotRising,
		},
		{
			name: "at min rise", phase: Heating, duty: timeprop.Full, rise: stallMinRise, span: stallWindow, want: None,
		},
		{
			name: "not yet window", phase: Heating, duty: timeprop.Full,
			rise: 0, span: stallWindow - testStep, want: None,
		},
		{name: "at min duty", phase: Heating, duty: stallMinDuty, rise: 0, span: stallWindow, want: NotRising},
		{name: "low duty is not judged", phase: Heating, duty: lowDuty, rise: 0, span: 2 * stallWindow, want: None},
		// 熱燗で水温の目標の近くに出ていた出力率では、上がらなくても判定しない
		{
			name: "field partial duty is not judged", phase: Heating, duty: fieldPartialDuty,
			rise: 0, span: 2 * stallWindow, want: None,
		},
		// Full の少し下で揺れていても、ほぼ全開なので判定する
		{name: "dither below full", phase: Heating, duty: ditherBelowFull, rise: 0, span: stallWindow, want: NotRising},
		{
			name: "holding is not judged", phase: Holding, duty: timeprop.Full,
			rise: 0, span: 2 * stallWindow, want: None,
		},
		{
			name: "keeps min rise for two windows", phase: Heating, duty: timeprop.Full,
			rise: stallMinRise, span: 2 * stallWindow, want: None,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			st := run(&m, base(), tt.span, tt.phase, tt.duty, ramp(tt.rise, stallWindow))
			if st.Reason != tt.want {
				t.Errorf("after %v: reason = %v, want %v", tt.span, st.Reason, tt.want)
			}
		})
	}
}

// TestNotRisingStartsFromFirstReading 「上がらない」の基準を、まだ読めていない水温（ゼロ値の 0℃）ではなく最初に読めた水温から取る
//
// 呼び出し側が Input.Duty の約束（前のループで実際に出した出力を渡す）を破り、読めないうちに高い出力を渡したときの守り
// loop は水温が使えるときしか出力を出さないので、loop からは届かない
// 0℃ を基準にすると最初の窓では室温の湯でも上がったように見え、断線に気づくのが 1 窓分遅れる
func TestNotRisingStartsFromFirstReading(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// unread 加熱を始めてから最初に読めるまでの時間
		unread time.Duration
	}{
		{name: "first reading after one step", unread: testStep},
		{name: "first reading just before timeout", unread: sensorTimeout - testStep},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			for at := time.Duration(0); at < tt.unread; at += testStep {
				m.Update(Input{Now: base().Add(at), Phase: Heating, Duty: timeprop.Full})
			}
			st := run(&m, base().Add(tt.unread), stallWindow, Heating, timeprop.Full, constant(roomTemp))
			if st.Reason != NotRising {
				t.Errorf("after first reading + %v: reason = %v, want %v", stallWindow, st.Reason, NotRising)
			}
		})
	}
}

func TestNotRisingMeasuredRates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		duty timeprop.Permille
		// rise per の間の水温の上昇（実機の実測）
		rise temperature.MilliCelsius
		per  time.Duration
		want Reason
	}{
		// 熱燗（50℃）で 49.6℃→51.5℃ と 5 分で 1.9℃ 上がっていたのに、窓が 5 分・2℃ のときは止めてしまった
		{
			name: "atsukan field case", duty: timeprop.Full,
			rise: 19 * temperature.Degree / 10, per: 5 * time.Minute, want: None,
		},
		// 出力を少し絞ったときの実測（stallMinDuty 未満なので上がり方によらず判定しないことを示す）
		{
			name: "partial duty field case", duty: fieldPartialDuty,
			rise: 3 * temperature.Degree / 10, per: time.Minute, want: None,
		},
		// 50℃ 付近の実測（約 0.38℃/分）
		{
			name: "50C rate", duty: timeprop.Full,
			rise: 38 * temperature.Degree / 100, per: time.Minute, want: None,
		},
		// 50℃ 付近の実測から外挿した 65℃ 付近（約 0.23℃/分）
		{
			name: "65C rate", duty: timeprop.Full,
			rise: 23 * temperature.Degree / 100, per: time.Minute, want: None,
		},
		// 実測からの近似で一番上がりにくい stallMinDuty・水温 70℃（約 0.14℃/分）
		{
			name: "95% at 70C rate", duty: stallMinDuty,
			rise: 14 * temperature.Degree / 100, per: time.Minute, want: None,
		},
		{name: "heater open", duty: timeprop.Full, rise: 0, per: time.Minute, want: NotRising},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			span := 2 * stallWindow
			st := run(&m, base(), span, Heating, tt.duty, ramp(tt.rise, tt.per))
			if st.Reason != tt.want {
				t.Errorf("after %v: reason = %v, want %v", span, st.Reason, tt.want)
			}
		})
	}
}

func TestNotRisingAfterHeaterBreaks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// flat 正常に上がったあとで止まっている時間
		flat time.Duration
		want Reason
	}{
		{name: "flat just below window", flat: stallWindow - testStep, want: None},
		{name: "flat for window", flat: stallWindow, want: NotRising},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// 最初の窓は正常に上がり、窓の終わりで断線して以後は上がらない
			var m Monitor
			rising := ramp(temperature.Degree, time.Minute)
			run(&m, base(), stallWindow, Heating, timeprop.Full, rising)
			top := rising(stallWindow)
			st := run(&m, base().Add(stallWindow+testStep), tt.flat-testStep, Heating, timeprop.Full, constant(top))
			if st.Reason != tt.want {
				t.Errorf("reason = %v, want %v", st.Reason, tt.want)
			}
		})
	}
}

func TestHeatingTimeout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		phase Phase
		span  time.Duration
		want  Reason
	}{
		{name: "just below limit", phase: Heating, span: maxHeatingTime - testStep, want: None},
		{name: "at limit", phase: Heating, span: maxHeatingTime, want: HeatingTimeout},
		{name: "holding is not counted", phase: Holding, span: maxHoldingTime - testStep, want: None},
		{name: "idle is not counted", phase: Idle, span: 2 * maxHeatingTime, want: None},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			st := run(&m, base(), tt.span, tt.phase, lowDuty, constant(roomTemp))
			if st.Reason != tt.want {
				t.Errorf("after %v: reason = %v, want %v", tt.span, st.Reason, tt.want)
			}
		})
	}
}

func TestHeatingTimeoutRestartsAfterIdle(t *testing.T) {
	t.Parallel()

	var m Monitor
	run(&m, base(), maxHeatingTime-testStep, Heating, lowDuty, constant(roomTemp))
	m.Update(measured(base().Add(maxHeatingTime), Idle, timeprop.Off, roomTemp))
	// Idle から加熱に戻るまでの 1 回分を含めて、上限の 1 回手前まで加熱する
	st := run(&m, base().Add(maxHeatingTime+testStep), maxHeatingTime-2*testStep, Heating, lowDuty, constant(roomTemp))
	if st.Reason != None {
		t.Errorf("reason = %v, want %v", st.Reason, None)
	}
}

func TestClockJumps(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// jump 加熱を before だけ続けたあとに時刻をずらす量
		jump   time.Duration
		before time.Duration
		after  time.Duration
		want   Reason
	}{
		{
			// 戻った分で加熱時間を数え直さず、合計で上限に達したら止める
			name: "backward does not reset heating time", jump: -maxHeatingTime,
			before: maxHeatingTime - 10*time.Minute, after: 10 * time.Minute, want: HeatingTimeout,
		},
		{
			name: "backward below limit", jump: -maxHeatingTime,
			before: maxHeatingTime - 10*time.Minute, after: 10*time.Minute - testStep, want: None,
		},
		{
			// 進んだ分はそのまま数える（安全側）
			name: "forward counts", jump: maxHeatingTime,
			before: time.Minute, after: 0, want: HeatingTimeout,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			run(&m, base(), tt.before, Heating, lowDuty, constant(roomTemp))
			st := run(&m, base().Add(tt.before+tt.jump), tt.after, Heating, lowDuty, constant(roomTemp))
			if st.Reason != tt.want {
				t.Errorf("reason = %v, want %v", st.Reason, tt.want)
			}
		})
	}
}

func TestLatch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// later 止めたあとに渡す、正常な状態に戻った入力の時刻のずれ
		later time.Duration
	}{
		{name: "normal input later", later: time.Minute},
		{name: "clock goes backward", later: -time.Hour},
		{name: "clock jumps forward", later: 24 * time.Hour},
		{name: "same time", later: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			if st := m.Update(measured(base(), Heating, timeprop.Full, waterLimit)); st.Reason != WaterTooHot {
				t.Fatalf("Update() reason = %v, want %v", st.Reason, WaterTooHot)
			}
			for _, phase := range []Phase{Heating, Holding, Idle} {
				st := m.Update(measured(base().Add(tt.later), phase, timeprop.Off, roomTemp))
				if st.Reason != WaterTooHot || st.HeatAllowed {
					t.Errorf("Update(%v) after stop = %+v, want {Reason:%v HeatAllowed:false}", phase, st, WaterTooHot)
				}
			}

			m.Reset()
			st := m.Update(measured(base().Add(tt.later), Heating, timeprop.Full, roomTemp))
			if st.Reason != None || !st.HeatAllowed {
				t.Errorf("Update() after Reset = %+v, want {Reason:%v HeatAllowed:true}", st, None)
			}
		})
	}
}

func TestHeatAllowed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		phase Phase
		want  bool
	}{
		{name: "idle", phase: Idle, want: false},
		{name: "heating", phase: Heating, want: true},
		{name: "holding", phase: Holding, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			st := m.Update(measured(base(), tt.phase, timeprop.Full, roomTemp))
			if st.HeatAllowed != tt.want {
				t.Errorf("Update(%v) HeatAllowed = %v, want %v", tt.phase, st.HeatAllowed, tt.want)
			}
		})
	}
}

func TestNotRisingWithDutyDips(t *testing.T) {
	t.Parallel()

	// pushedBefore 最初に全開で加熱する時間
	const pushedBefore = 4 * time.Minute
	tests := []struct {
		name string
		duty func(time.Duration) timeprop.Permille
		span time.Duration
		want Reason
	}{
		{
			// 出力率が stallMinDuty 前後で揺れ、10 秒ごとに 1 秒だけ下回る
			name: "short dips keep tracking",
			duty: func(at time.Duration) timeprop.Permille {
				if at%(10*time.Second) == 0 {
					return lowDuty
				}
				return timeprop.Full
			},
			span: 2 * stallWindow, want: NotRising,
		},
		{
			name: "dip just below reset time",
			duty: dipFor(pushedBefore, stallResetAfter-testStep),
			// 一時停止の前後で全開の合計が stallWindow になるところまで
			span: stallWindow + stallResetAfter - testStep, want: NotRising,
		},
		{
			name: "dip at reset time restarts tracking",
			duty: dipFor(pushedBefore, stallResetAfter),
			span: pushedBefore + stallResetAfter + stallWindow - testStep, want: None,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			st := runDuty(&m, base(), tt.span, Heating, tt.duty, constant(roomTemp))
			if st.Reason != tt.want {
				t.Errorf("after %v: reason = %v, want %v", tt.span, st.Reason, tt.want)
			}
		})
	}
}

// dipFor 全開で始め、from を過ぎてから length の間だけ lowDuty に下げる出力率
func dipFor(from, length time.Duration) func(time.Duration) timeprop.Permille {
	return func(at time.Duration) timeprop.Permille {
		if at > from && at <= from+length {
			return lowDuty
		}
		return timeprop.Full
	}
}

func TestRiseWindowSpacing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		samples []sample
		want    bool
	}{
		{
			// 読めない時間で間が空いても、窓の長さ（1 分）ではなく実際の 40 秒で割る（2.25℃/分）
			name:    "gap divides by actual span",
			samples: []sample{{at: 0, temp: roomTemp}, {at: 40 * time.Second, temp: roomTemp + 1500}},
			want:    false,
		},
		{
			name:    "gap at limit rate",
			samples: []sample{{at: 0, temp: roomTemp}, {at: 40 * time.Second, temp: roomTemp + 2*temperature.Degree}},
			want:    true,
		},
		{
			name:    "fast but below min span",
			samples: []sample{{at: 0, temp: roomTemp}, {at: riseMinSpan - riseSampleInterval, temp: roomTemp + maxStep}},
			want:    false,
		},
		{
			name:    "single sample",
			samples: []sample{{at: 0, temp: roomTemp}},
			want:    false,
		},
		{
			name:    "empty",
			samples: nil,
			want:    false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var w riseWindow
			for _, s := range tt.samples {
				w.add(s.at, s.temp)
			}
			if got := w.tooFast(); got != tt.want {
				t.Errorf("tooFast() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestHotWaterBeforeHeating(t *testing.T) {
	t.Parallel()

	// Idle の間に上限以上の湯を入れたら、加熱を始めた最初の Update（まだ測り終えていない）で止める
	var m Monitor
	m.Update(measured(base(), Idle, timeprop.Off, waterLimit))
	st := m.Update(Input{Now: base().Add(testStep), Phase: Heating, Duty: timeprop.Full})
	if st.Reason != WaterTooHot || st.HeatAllowed {
		t.Errorf("Update() = %+v, want {Reason:%v HeatAllowed:false}", st, WaterTooHot)
	}
}

func TestHugeClockJump(t *testing.T) {
	t.Parallel()

	// farYears time.Duration で表せないほど先までの年数（now.Sub が最大値で頭打ちになる）
	const farYears = 300
	tests := []struct {
		name  string
		phase Phase
		// measuredBefore 飛ぶ前に測り終えていたか
		measuredBefore bool
		// jumps 時刻が farYears 年先へ飛ぶ回数（足し続けると溢れる）
		jumps int
		// last 最後の Update の段階（測り終えていない）
		last Phase
		want Reason
	}{
		{name: "idle without readings then heating", phase: Idle, jumps: 2, last: Heating, want: WaterSensorFault},
		{name: "holding", phase: Holding, measuredBefore: true, jumps: 1, last: Holding, want: WaterSensorFault},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			now := base()
			in := Input{Now: now, Phase: tt.phase, Duty: lowDuty}
			if tt.measuredBefore {
				in = measured(now, tt.phase, lowDuty, roomTemp)
			}
			m.Update(in)
			for range tt.jumps {
				now = now.AddDate(farYears, 0, 0)
				m.Update(Input{Now: now, Phase: tt.phase, Duty: lowDuty})
			}
			st := m.Update(Input{Now: now.Add(testStep), Phase: tt.last, Duty: lowDuty})
			if st.Reason != tt.want {
				t.Errorf("reason = %v, want %v", st.Reason, tt.want)
			}
		})
	}
}

func TestHugeClockJumpWithReadings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		phase Phase
		want  Reason
	}{
		{name: "heating", phase: Heating, want: HeatingTimeout},
		{name: "holding", phase: Holding, want: HoldingTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// 測り終えたまま時刻だけ大きく飛んでも、溢れて負に回り込まずタイムアウトで止まる
			var m Monitor
			m.Update(measured(base(), tt.phase, lowDuty, roomTemp))
			st := m.Update(measured(base().AddDate(300, 0, 0), tt.phase, lowDuty, roomTemp))
			if st.Reason != tt.want {
				t.Errorf("reason = %v, want %v", st.Reason, tt.want)
			}
		})
	}
}

// TestElapsedCapped 時刻が大きく飛んだ Update で、数える経過時間がそれぞれの上限で頭打ちになるか
//
// 溢れは maxElapsedPerUpdate と各所の min の二重で防いでいて、片方を外しても止める判定は変わらないので、数えた値を直接見る
func TestElapsedCapped(t *testing.T) {
	t.Parallel()

	// farYears time.Duration で表せないほど先までの年数（now.Sub が最大値で頭打ちになる）
	const farYears = 300
	tests := []struct {
		name  string
		phase Phase
		// measured 飛んだ Update でも測り終えているか
		measured bool
		jumps    int
		// wantUptime 戻らない経過時間（飛ぶたびに、判定に使ういちばん長い時間 maxHoldingTotal だけ進む）
		wantUptime  time.Duration
		wantHeating time.Duration
		wantHolding time.Duration
		wantSinceOK time.Duration
	}{
		{
			name: "idle without readings", phase: Idle, jumps: 3,
			wantUptime: 3 * maxHoldingTotal, wantSinceOK: sensorTimeout,
		},
		{
			name: "heating", phase: Heating, measured: true, jumps: 1,
			wantUptime: maxHoldingTotal, wantHeating: maxHeatingTime,
		},
		{
			name: "holding", phase: Holding, measured: true, jumps: 1,
			wantUptime: maxHoldingTotal, wantHolding: maxHoldingTime,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			now := base()
			m.Update(measured(now, tt.phase, lowDuty, roomTemp))
			for range tt.jumps {
				now = now.AddDate(farYears, 0, 0)
				in := Input{Now: now, Phase: tt.phase, Duty: lowDuty}
				if tt.measured {
					in = measured(now, tt.phase, lowDuty, roomTemp)
				}
				m.Update(in)
			}
			if m.uptime != tt.wantUptime {
				t.Errorf("uptime = %v, want %v", m.uptime, tt.wantUptime)
			}
			if m.heatingTime != tt.wantHeating || m.holdingTime != tt.wantHolding {
				t.Errorf("heatingTime, holdingTime = %v, %v, want %v, %v",
					m.heatingTime, m.holdingTime, tt.wantHeating, tt.wantHolding)
			}
			if m.water.sinceOK != tt.wantSinceOK || m.sake.sinceOK != tt.wantSinceOK {
				t.Errorf("sinceOK (water, sake) = %v, %v, want %v", m.water.sinceOK, m.sake.sinceOK, tt.wantSinceOK)
			}
		})
	}
}

// TestLongIdleWithoutReadings 読めないまま Idle で長く置かれ、maxElapsedPerUpdate で頭打ちにした経過時間でも足し続ければ溢れるほどたってから加熱しても、センサー異常で止まるか
func TestLongIdleWithoutReadings(t *testing.T) {
	t.Parallel()

	// overflowUpdates maxElapsedPerUpdate ずつ足して int64 を超える回数（sinceOK の min がないと負に回り込む）
	overflowUpdates := int(math.MaxInt64/int64(maxElapsedPerUpdate)) + 1
	tests := []struct {
		name string
		last Phase
		want Reason
	}{
		{name: "heating", last: Heating, want: WaterSensorFault},
		{name: "holding", last: Holding, want: WaterSensorFault},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			now := base()
			m.Update(Input{Now: now, Phase: Idle, Duty: timeprop.Off})
			for range overflowUpdates {
				now = now.Add(maxElapsedPerUpdate)
				m.Update(Input{Now: now, Phase: Idle, Duty: timeprop.Off})
			}
			st := m.Update(Input{Now: now.Add(testStep), Phase: tt.last, Duty: lowDuty})
			if st.Reason != tt.want {
				t.Errorf("reason = %v, want %v", st.Reason, tt.want)
			}
		})
	}
}

func TestResetWhileHeating(t *testing.T) {
	t.Parallel()

	// Reset は Idle に戻してから呼ぶ前提で、加熱中に呼ぶと加熱時間を最初から数え直す
	tests := []struct {
		name string
		// after Reset のあとに加熱を続ける時間
		after time.Duration
		want  Reason
	}{
		{name: "restarts heating time", after: maxHeatingTime - testStep, want: None},
		{name: "times out from reset", after: maxHeatingTime, want: HeatingTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			run(&m, base(), maxHeatingTime-testStep, Heating, lowDuty, constant(roomTemp))
			m.Reset()
			st := run(&m, base().Add(maxHeatingTime), tt.after, Heating, lowDuty, constant(roomTemp))
			if st.Reason != tt.want {
				t.Errorf("reason = %v, want %v", st.Reason, tt.want)
			}
		})
	}
}

func TestStatusReadings(t *testing.T) {
	t.Parallel()

	jumped := valid(roomTemp + maxStep + 1)
	tests := []struct {
		name      string
		phase     Phase
		water     thermometer.Result
		sake      thermometer.Result
		wantWater Reading
		wantSake  Reading
	}{
		{
			name: "both valid", phase: Heating, water: valid(roomTemp + 1), sake: valid(roomTemp + 2),
			wantWater: Reading{Temp: roomTemp + 1, Valid: true}, wantSake: Reading{Temp: roomTemp + 2, Valid: true},
		},
		{
			name: "read error", phase: Heating, water: valid(roomTemp), sake: thermometer.Result{Err: errRead},
			wantWater: Reading{Temp: roomTemp, Valid: true}, wantSake: Reading{},
		},
		{
			name: "jumped sake is not reported", phase: Holding, water: valid(roomTemp), sake: jumped,
			wantWater: Reading{Temp: roomTemp, Valid: true}, wantSake: Reading{},
		},
		{
			name: "idle reports jumped value", phase: Idle, water: jumped, sake: valid(roomTemp),
			wantWater: Reading{Temp: jumped.Temp, Valid: true}, wantSake: Reading{Temp: roomTemp, Valid: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			m.Update(measured(base(), tt.phase, timeprop.Full, roomTemp))
			st := m.Update(Input{
				Now: base().Add(testStep), Phase: tt.phase, Duty: timeprop.Full,
				Measured: true, Water: tt.water, Sake: tt.sake,
			})
			if st.Water != tt.wantWater || st.Sake != tt.wantSake {
				t.Errorf("Update() water, sake = %+v, %+v, want %+v, %+v", st.Water, st.Sake, tt.wantWater, tt.wantSake)
			}
		})
	}
}

func TestReadingsAfterStop(t *testing.T) {
	t.Parallel()

	// 止めたあとも画面に出せるよう、読み取りは追い続ける
	var m Monitor
	m.Update(measured(base(), Heating, timeprop.Full, waterLimit))
	st := m.Update(measured(base().Add(testStep), Heating, timeprop.Off, waterLimit-1))
	want := Reading{Temp: waterLimit - 1, Valid: true}
	if st.Reason != WaterTooHot || st.Water != want {
		t.Errorf("Update() = %+v, want Reason %v and Water %+v", st, WaterTooHot, want)
	}
}

func TestHoldingTimeout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		span        time.Duration
		want        Reason
		wantLeft    time.Duration
		wantWarning bool
		// wantExtend Status.CanExtend
		wantExtend bool
	}{
		{name: "start", span: 0, want: None, wantLeft: maxHoldingTime, wantExtend: true},
		{
			name: "just before warning", span: maxHoldingTime - holdingWarnBefore - testStep,
			want: None, wantLeft: holdingWarnBefore + testStep, wantExtend: true,
		},
		{
			name: "warning", span: maxHoldingTime - holdingWarnBefore,
			want: None, wantLeft: holdingWarnBefore, wantWarning: true, wantExtend: true,
		},
		{
			name: "just below limit", span: maxHoldingTime - testStep,
			want: None, wantLeft: testStep, wantWarning: true, wantExtend: true,
		},
		{name: "at limit", span: maxHoldingTime, want: HoldingTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			st := run(&m, base(), tt.span, Holding, lowDuty, constant(roomTemp))
			if st.Reason != tt.want || st.HoldingLeft != tt.wantLeft || st.HoldingWarning != tt.wantWarning ||
				st.CanExtend != tt.wantExtend {
				t.Errorf("after %v: %+v, want Reason %v HoldingLeft %v HoldingWarning %v CanExtend %v",
					tt.span, st, tt.want, tt.wantLeft, tt.wantWarning, tt.wantExtend)
			}
		})
	}
}

func TestHoldingNotReportedWhileHeating(t *testing.T) {
	t.Parallel()

	var m Monitor
	st := m.Update(measured(base(), Heating, lowDuty, roomTemp))
	if st.HoldingLeft != 0 || st.HoldingWarning || st.CanExtend {
		t.Errorf("Update() = %+v, want no holding time while heating", st)
	}
}

func TestExtendHolding(t *testing.T) {
	t.Parallel()

	// before 延長する前に保温した時間
	const before = time.Hour
	tests := []struct {
		name    string
		extends int
		// wantExtended 最後の ExtendHolding の結果
		wantExtended bool
		// total 保温した時間の合計（延長しても経過時間は数え直さない）
		total       time.Duration
		want        Reason
		wantLeft    time.Duration
		wantWarning bool
		// wantExtend Status.CanExtend
		wantExtend bool
	}{
		{
			name: "once just below new limit", extends: 1, wantExtended: true,
			total: maxHoldingTime + holdingExtension - testStep, want: None, wantLeft: testStep, wantWarning: true,
			wantExtend: true,
		},
		{
			name: "once warning moves", extends: 1, wantExtended: true,
			total: maxHoldingTime, want: None, wantLeft: holdingExtension, wantExtend: true,
		},
		{
			name: "once at new limit", extends: 1, wantExtended: true,
			total: maxHoldingTime + holdingExtension, want: HoldingTimeout,
		},
		{
			name: "twice reaches total", extends: 2, wantExtended: true,
			total: maxHoldingTotal - testStep, want: None, wantLeft: testStep, wantWarning: true,
		},
		{name: "beyond total is refused", extends: 3, wantExtended: false, total: maxHoldingTotal, want: HoldingTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			run(&m, base(), before, Holding, lowDuty, constant(roomTemp))
			var extended bool
			for range tt.extends {
				extended = m.ExtendHolding()
			}
			if extended != tt.wantExtended {
				t.Errorf("ExtendHolding() = %v, want %v", extended, tt.wantExtended)
			}
			// 延長の前後の 1 回分（testStep）も保温時間に数える
			st := run(&m, base().Add(before+testStep), tt.total-before-testStep, Holding, lowDuty, constant(roomTemp))
			if st.Reason != tt.want || st.HoldingLeft != tt.wantLeft || st.HoldingWarning != tt.wantWarning ||
				st.CanExtend != tt.wantExtend {
				t.Errorf("after %v: %+v, want Reason %v HoldingLeft %v HoldingWarning %v CanExtend %v",
					tt.total, st, tt.want, tt.wantLeft, tt.wantWarning, tt.wantExtend)
			}
		})
	}
}

func TestExtendHoldingIgnored(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// prepare ExtendHolding を呼ぶ前の状態にする
		prepare func(m *Monitor)
	}{
		{name: "before any update", prepare: func(*Monitor) {}},
		{name: "idle", prepare: func(m *Monitor) { m.Update(measured(base(), Idle, timeprop.Off, roomTemp)) }},
		{name: "heating", prepare: func(m *Monitor) { m.Update(measured(base(), Heating, lowDuty, roomTemp)) }},
		{
			name:    "stopped while holding",
			prepare: func(m *Monitor) { m.Update(measured(base(), Holding, lowDuty, waterLimit)) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			tt.prepare(&m)
			if m.ExtendHolding() {
				t.Errorf("ExtendHolding() = true, want false")
			}
		})
	}
}

func TestHoldingResetsInIdle(t *testing.T) {
	t.Parallel()

	// 保温して延長したあと Idle に戻ると、保温時間も延長も消える
	var m Monitor
	run(&m, base(), time.Hour, Holding, lowDuty, constant(roomTemp))
	if !m.ExtendHolding() {
		t.Fatalf("ExtendHolding() = false, want true")
	}
	m.Update(measured(base().Add(time.Hour+testStep), Idle, timeprop.Off, roomTemp))
	start := base().Add(time.Hour + 2*testStep)
	// Idle から保温に戻るまでの 1 回分（testStep）は保温時間に数える
	if st := m.Update(measured(start, Holding, lowDuty, roomTemp)); st.HoldingLeft != maxHoldingTime-testStep {
		t.Errorf("HoldingLeft after idle = %v, want %v", st.HoldingLeft, maxHoldingTime-testStep)
	}
	st := run(&m, start.Add(testStep), maxHoldingTime-testStep, Holding, lowDuty, constant(roomTemp))
	if st.Reason != HoldingTimeout {
		t.Errorf("reason = %v, want %v", st.Reason, HoldingTimeout)
	}
}

func TestUnknownPhase(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		phase Phase
	}{
		{name: "above holding", phase: Holding + 1},
		{name: "negative", phase: Idle - 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// 呼び出し側の変換の誤りなので、正常な読み取りでもヒーターを ON にさせない
			var m Monitor
			st := m.Update(measured(base(), tt.phase, timeprop.Full, roomTemp))
			if st.Reason != None || st.HeatAllowed || st.CanExtend || st.HoldingLeft != 0 {
				t.Errorf("Update(%d) = %+v, want no stop, HeatAllowed false and no holding", tt.phase, st)
			}
			if m.ExtendHolding() {
				t.Errorf("ExtendHolding() after Update(%d) = true, want false", tt.phase)
			}

			// Heating として判定を続けるので、加熱時間の上限で止まる
			st = run(&m, base().Add(testStep), maxHeatingTime-testStep, tt.phase, lowDuty, constant(roomTemp))
			if st.Reason != HeatingTimeout {
				t.Errorf("reason = %v, want %v", st.Reason, HeatingTimeout)
			}
		})
	}
}

// allCauses judge の順に並べた、None 以外の止める理由
func allCauses() []Reason {
	return []Reason{
		WaterSensorFault, SakeSensorFault, WaterTooHot, RisingTooFast,
		NotRising, HeatingTimeout, HoldingTimeout,
	}
}

// cause m を r の理由が成り立つ状態にし、judge に渡す stalled を返す
//
// 「上昇が急すぎる」と「上がらない」、加熱と保温の時間の超過のように Update では同時に起こせない組み合わせもあるので、状態を直接作る
func cause(t *testing.T, m *Monitor, r Reason) bool {
	t.Helper()

	switch r {
	case WaterSensorFault:
		m.water.failures = maxConsecutiveFailures
	case SakeSensorFault:
		m.sake.failures = maxConsecutiveFailures
	case WaterTooHot:
		m.water.hasTemp = true
		m.water.temp = waterLimit
	case RisingTooFast:
		m.rise.add(0, roomTemp)
		m.rise.add(riseWindowSpan, roomTemp+fastRisePerMinute)
	case NotRising:
		return true
	case HeatingTimeout:
		m.heatingTime = maxHeatingTime
	case HoldingTimeout:
		m.holdingTime = maxHoldingTime
	case None:
		t.Fatalf("cause(%v): None has no state to cause", r)
	default:
		t.Fatalf("cause(%v): unsupported reason", r)
	}
	return false
}

func TestJudgePriority(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name   string
		causes []Reason
		want   Reason
	}
	// 理由が 1 つだけなら、その理由が返る（cause の作る状態がその理由を満たしているか）
	causes := allCauses()
	tests := make([]testCase, 0, len(causes))
	for _, r := range causes {
		tests = append(tests, testCase{name: "only " + r.String(), causes: []Reason{r}, want: r})
	}
	tests = append(tests, []testCase{
		{name: "nothing", want: None},
		// 隣り合う順位の組み合わせ（どこを入れ替えても落ちるように）
		{name: "water fault over sake fault", causes: []Reason{WaterSensorFault, SakeSensorFault}, want: WaterSensorFault},
		{name: "sake fault over water too hot", causes: []Reason{SakeSensorFault, WaterTooHot}, want: SakeSensorFault},
		{name: "water too hot over rising too fast", causes: []Reason{WaterTooHot, RisingTooFast}, want: WaterTooHot},
		{name: "rising too fast over not rising", causes: []Reason{RisingTooFast, NotRising}, want: RisingTooFast},
		{name: "not rising over heating timeout", causes: []Reason{NotRising, HeatingTimeout}, want: NotRising},
		{
			name:   "heating timeout over holding timeout",
			causes: []Reason{HeatingTimeout, HoldingTimeout}, want: HeatingTimeout,
		},
		// センサー異常はほかのどの理由より先
		{name: "water fault over water too hot", causes: []Reason{WaterSensorFault, WaterTooHot}, want: WaterSensorFault},
		{
			name:   "water fault over holding timeout",
			causes: []Reason{WaterSensorFault, HoldingTimeout}, want: WaterSensorFault,
		},
		{name: "sake fault over rising too fast", causes: []Reason{SakeSensorFault, RisingTooFast}, want: SakeSensorFault},
		{name: "sake fault over heating timeout", causes: []Reason{SakeSensorFault, HeatingTimeout}, want: SakeSensorFault},
		// 離れた順位の組み合わせ
		{name: "water too hot over heating timeout", causes: []Reason{WaterTooHot, HeatingTimeout}, want: WaterTooHot},
		{name: "water too hot over not rising", causes: []Reason{WaterTooHot, NotRising}, want: WaterTooHot},
		{name: "rising too fast over holding timeout", causes: []Reason{RisingTooFast, HoldingTimeout}, want: RisingTooFast},
		{name: "not rising over holding timeout", causes: []Reason{NotRising, HoldingTimeout}, want: NotRising},
		{name: "all at once", causes: causes, want: WaterSensorFault},
		{name: "all but sensors", causes: causes[slices.Index(causes, WaterTooHot):], want: WaterTooHot},
	}...)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m Monitor
			stalled := false
			for _, r := range tt.causes {
				stalled = cause(t, &m, r) || stalled
			}
			if got := m.judge(stalled); got != tt.want {
				t.Errorf("judge(%v) with %v = %v, want %v", stalled, tt.causes, got, tt.want)
			}
		})
	}
}

// TestWaterFaultOverWaterTooHotThroughUpdate 水温が上限を超えたまま読めなくなったら、Update でもセンサー異常を返す
func TestWaterFaultOverWaterTooHotThroughUpdate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		water thermometer.Result
		want  Reason
	}{
		{name: "read fails after silence", water: thermometer.Result{Err: errRead}, want: WaterSensorFault},
		{name: "reads again", water: valid(waterLimit), want: WaterTooHot},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Idle では止めないので、上限の水温を覚えたまま加熱に入れる
			var m Monitor
			m.Update(measured(base(), Idle, timeprop.Off, waterLimit))
			in := Input{
				Now: base().Add(sensorTimeout), Phase: Heating, Duty: timeprop.Full,
				Measured: true, Water: tt.water, Sake: valid(roomTemp),
			}
			if st := m.Update(in); st.Reason != tt.want {
				t.Errorf("Update() reason = %v, want %v", st.Reason, tt.want)
			}
		})
	}
}
