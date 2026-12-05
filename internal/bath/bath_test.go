package bath

import (
	"math"
	"testing"
	"time"

	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/timeprop"
)

const (
	// testTarget テストで使う目標の酒温（熱燗）
	testTarget = 50 * temperature.Degree
	// testInterval Update を呼ぶ間隔
	testInterval = time.Second
	// halfDegree 0.5 ℃
	halfDegree = temperature.Degree / 2
	// steadySake trim が増えも減りもしない酒温
	steadySake = testTarget + trimAim
)

// base テストの時刻の起点（値に意味はない）
func base() time.Time {
	return time.Date(2026, time.November, 19, 0, 0, 0, 0, time.UTC)
}

// valid 使える読み取り t を返す
func valid(t temperature.MilliCelsius) safety.Reading {
	return safety.Reading{Temp: t, Valid: true}
}

// input 時刻 base()+at の、水温 water・酒温 sake・目標 testTarget の Input を返す
func input(at time.Duration, water, sake temperature.MilliCelsius) Input {
	return Input{Now: base().Add(at), Target: testTarget, Water: valid(water), Sake: valid(sake)}
}

// run c に水温 water・酒温 steadySake を testInterval ごとに span の間渡し、最後の出力率を返す
//
// 酒温を steadySake にして trim を動かさず、内側の PI だけを見る
func run(c *Controller, from, span time.Duration, water temperature.MilliCelsius) timeprop.Permille {
	duty := timeprop.Off
	for at := from; at < from+span; at += testInterval {
		duty = c.Update(input(at, water, steadySake))
	}
	return duty
}

// steadyWater 酒温が steadySake で trim がないときの水温の目標
func steadyWater() temperature.MilliCelsius {
	var c Controller
	return c.waterTarget(testTarget, steadySake)
}

func TestHoldMargin(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target temperature.MilliCelsius
		want   temperature.MilliCelsius
	}{
		{name: "below reference", target: holdMarginReference - 5*temperature.Degree, want: holdMarginBase},
		{name: "at reference", target: holdMarginReference, want: holdMarginBase},
		{name: "hinatakan", target: 30 * temperature.Degree, want: 1300 * temperature.MilliCelsius(1)},
		{name: "atsukan", target: 50 * temperature.Degree, want: 2700 * temperature.MilliCelsius(1)},
		{name: "tobikiri", target: 55 * temperature.Degree, want: 3050 * temperature.MilliCelsius(1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := holdMargin(tt.target); got != tt.want {
				t.Errorf("holdMargin(%v) = %v, want %v", tt.target, got, tt.want)
			}
		})
	}
}

func TestControllerWaterTarget(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target temperature.MilliCelsius
		sake   temperature.MilliCelsius
		// trim Controller の trim
		trim int64
		want temperature.MilliCelsius
	}{
		{name: "sake at target", target: testTarget, sake: testTarget, want: testTarget + holdMargin(testTarget)},
		{
			name:   "sake 2 degrees short",
			target: testTarget,
			sake:   testTarget - 2*temperature.Degree,
			want:   testTarget + holdMargin(testTarget) + temperature.Degree,
		},
		{
			name:   "sake 2 degrees over",
			target: testTarget,
			sake:   testTarget + 2*temperature.Degree,
			want:   testTarget + holdMargin(testTarget) - temperature.Degree,
		},
		{name: "cold sake is capped", target: 55 * temperature.Degree, sake: 0, want: waterCeiling},
		{name: "target above ceiling is capped", target: waterCeiling, sake: waterCeiling, want: waterCeiling},
		{name: "lowest sake reading is capped", target: testTarget, sake: math.MinInt32, want: waterCeiling},
		{name: "highest sake reading is floored", target: testTarget, sake: math.MaxInt32, want: waterFloor},
		{
			name: "full trim", target: testTarget, sake: testTarget, trim: maxTrim(),
			want: testTarget + holdMargin(testTarget) + trimLimit,
		},
		{
			name:   "trim does not exceed ceiling",
			target: 55 * temperature.Degree,
			sake:   30 * temperature.Degree,
			trim:   maxTrim(),
			want:   waterCeiling,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := Controller{trim: tt.trim}
			if got := c.waterTarget(tt.target, tt.sake); got != tt.want {
				t.Errorf("waterTarget(%v, %v) with trim %d = %v, want %v", tt.target, tt.sake, tt.trim, got, tt.want)
			}
		})
	}
}

func TestUpdateFirstCall(t *testing.T) {
	t.Parallel()

	sake := steadySake
	waterTarget := steadyWater()
	tests := []struct {
		name  string
		water temperature.MilliCelsius
		want  timeprop.Permille
	}{
		{name: "far below clamps to full", water: 20 * temperature.Degree, want: timeprop.Full},
		{name: "1 degree below", water: waterTarget - temperature.Degree, want: proportionalPermillePerDegree},
		{name: "at water target", water: waterTarget, want: timeprop.Off},
		{name: "above clamps to off", water: waterTarget + temperature.Degree, want: timeprop.Off},
		{name: "at safety limit clamps to off", water: 80 * temperature.Degree, want: timeprop.Off},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var c Controller
			if got := c.Update(input(0, tt.water, sake)); got != tt.want {
				t.Errorf("Update(water %v, sake %v) = %d, want %d", tt.water, sake, got, tt.want)
			}
		})
	}
}

func TestWaterSetpoint(t *testing.T) {
	t.Parallel()

	cold := 20 * temperature.Degree
	tests := []struct {
		name string
		// inputs 順に Update に渡す入力
		inputs []Input
		reset  bool
		// want wantOK が true のときだけ比べる（false のときの値は使わない）
		want   temperature.MilliCelsius
		wantOK bool
	}{
		{name: "before update", inputs: nil, wantOK: false},
		{
			name:   "aiming",
			inputs: []Input{input(0, cold, steadySake)},
			want:   steadyWater(),
			wantOK: true,
		},
		{
			name: "invalid reading after aiming",
			inputs: []Input{
				input(0, cold, steadySake),
				{Now: base().Add(testInterval), Target: testTarget, Water: safety.Reading{}, Sake: valid(steadySake)},
			},
			wantOK: false,
		},
		{
			name: "sake cutoff after aiming",
			inputs: []Input{
				input(0, cold, steadySake),
				input(testInterval, cold, testTarget+sakeCutoff),
			},
			wantOK: false,
		},
		{name: "reset", inputs: []Input{input(0, cold, steadySake)}, reset: true, wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var c Controller
			for _, in := range tt.inputs {
				c.Update(in)
			}
			if tt.reset {
				c.Reset()
			}
			got, ok := c.WaterSetpoint()
			if ok != tt.wantOK || (ok && got != tt.want) {
				t.Errorf("WaterSetpoint() = %v, %t, want %v, %t", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestUpdateInvalidReading(t *testing.T) {
	t.Parallel()

	cold := 20 * temperature.Degree
	tests := []struct {
		name        string
		water, sake safety.Reading
	}{
		{name: "water invalid", water: safety.Reading{Temp: cold}, sake: valid(cold)},
		{name: "sake invalid", water: valid(cold), sake: safety.Reading{Temp: cold}},
		{name: "both invalid", water: safety.Reading{}, sake: safety.Reading{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// 積分が溜まった状態でも Off にし、積分は進めない
			var c Controller
			run(&c, 0, time.Minute, steadyWater()-temperature.Degree)
			c.trim = maxTrim() / 2
			before := c
			in := Input{Now: base().Add(time.Hour), Target: testTarget, Water: tt.water, Sake: tt.sake}
			if got := c.Update(in); got != timeprop.Off {
				t.Errorf("Update(water %+v, sake %+v) = %d, want %d", tt.water, tt.sake, got, timeprop.Off)
			}
			if c.integral != before.integral || c.trim != before.trim {
				t.Errorf("after invalid reading, integral, trim = %d, %d, want unchanged %d, %d",
					c.integral, c.trim, before.integral, before.trim)
			}
		})
	}
}

func TestUpdateLowersAsSakeApproaches(t *testing.T) {
	t.Parallel()

	// 湯を目標より少し上に保ったまま酒温だけ上げていくと、出力率は下がっていく
	water := testTarget + holdMargin(testTarget) + temperature.Degree
	sakes := []temperature.MilliCelsius{
		testTarget - 10*temperature.Degree,
		testTarget - 5*temperature.Degree,
		testTarget - 3*temperature.Degree,
		testTarget - temperature.Degree,
		testTarget,
	}
	prev := timeprop.Full
	for _, sake := range sakes {
		var c Controller
		got := c.Update(input(0, water, sake))
		if got > prev {
			t.Errorf("Update(water %v, sake %v) = %d, want <= %d (previous, cooler sake)", water, sake, got, prev)
		}
		prev = got
	}
	if prev != timeprop.Off {
		t.Errorf("Update(water %v, sake %v) = %d, want %d", water, testTarget, prev, timeprop.Off)
	}
}

func TestUpdateHolding(t *testing.T) {
	t.Parallel()

	// 保温中に損失で水温が水温の目標より少し下に留まると、積分で出力を足していく
	waterTarget := steadyWater()
	// 0.5℃ 下に 5 分置いたときの出力率: 比例分と、最後の呼び出しの前までの（testInterval を除いた）時間の積分分
	const (
		buildSpan  = 5 * time.Minute
		halfBelowP = int64(halfDegree) * proportionalPermillePerDegree / int64(temperature.Degree)
		buildMilli = int64((buildSpan - testInterval) / time.Millisecond)
		halfBelowI = int64(halfDegree) * buildMilli * integralPermillePerDegreeMinute / integralUnit
	)
	tests := []struct {
		name  string
		water temperature.MilliCelsius
		span  time.Duration
		want  timeprop.Permille
	}{
		{name: "at water target keeps off", water: waterTarget, span: 10 * time.Minute, want: timeprop.Off},
		{
			name:  "half degree below builds up",
			water: waterTarget - halfDegree,
			span:  buildSpan,
			want:  timeprop.Permille(halfBelowP + halfBelowI),
		},
		{name: "long below stops at full", water: waterTarget - halfDegree, span: time.Hour, want: timeprop.Full},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var c Controller
			if got := run(&c, 0, tt.span, tt.water); got != tt.want {
				t.Errorf("after %v at water %v, Update() = %d, want %d", tt.span, tt.water, got, tt.want)
			}
			if c.integral < 0 || c.integral > maxIntegral() {
				t.Errorf("integral = %d, want within [0, %d]", c.integral, maxIntegral())
			}
		})
	}
}

func TestUpdateNoWindup(t *testing.T) {
	t.Parallel()

	waterTarget := steadyWater()
	tests := []struct {
		name string
		// saturate 張り付かせる水温（1 時間続ける）
		saturate temperature.MilliCelsius
	}{
		{name: "stuck at full", saturate: 20 * temperature.Degree},
		{name: "stuck at off", saturate: waterTarget + 10*temperature.Degree},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// 積分を少し溜めてから張り付かせ、水温の目標に戻ったときに張り付く前と同じ出力率に戻るか
			var c Controller
			run(&c, 0, time.Minute, waterTarget-halfDegree)
			before := c.integralPermille()
			run(&c, time.Minute, time.Hour, tt.saturate)
			at := time.Minute + time.Hour
			if got := c.Update(input(at, waterTarget, steadySake)); int64(got) != before {
				t.Errorf("Update() back at water target = %d, want %d (integral before saturation)", got, before)
			}
		})
	}
}

func TestUpdateElapsed(t *testing.T) {
	t.Parallel()

	water := steadyWater() - temperature.Degree
	tests := []struct {
		name string
		// second 2 回目の Update の時刻（1 回目は 0）
		second time.Duration
		// want 2 回目までに積分に数える時間
		want time.Duration
	}{
		{name: "one interval", second: testInterval, want: testInterval},
		{name: "same time", second: 0, want: 0},
		{name: "clock went back", second: -time.Hour, want: 0},
		{name: "long gap is capped", second: time.Hour, want: maxElapsedPerUpdate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var c Controller
			c.Update(input(0, water, steadySake))
			c.Update(input(tt.second, water, steadySake))
			want := int64(temperature.Degree) * tt.want.Milliseconds()
			if c.integral != want {
				t.Errorf("integral = %d, want %d", c.integral, want)
			}
		})
	}
}

func TestReset(t *testing.T) {
	t.Parallel()

	var c Controller
	run(&c, 0, time.Minute, testTarget)
	c.trim = maxTrim()
	c.Reset()
	if c != (Controller{}) {
		t.Errorf("after Reset, Controller = %+v, want zero value", c)
	}
}

// learning 水温・酒温とも目標の少し下で span の間 Update し、内側の積分と trim の両方を溜めた Controller と、最後の Update の時刻を返す
func learning(span time.Duration) (Controller, time.Duration) {
	var c Controller
	sake := testTarget - temperature.Degree
	water := c.waterTarget(testTarget, sake) - halfDegree
	last := span - testInterval
	for at := time.Duration(0); at <= last; at += testInterval {
		c.Update(input(at, water, sake))
	}
	return c, last
}

func TestResume(t *testing.T) {
	t.Parallel()

	// shortPause 手動で止めてすぐ再開したときの、止めていた時間
	const shortPause = 18 * time.Second

	tests := []struct {
		name string
		// pauses Resume のあとの Update の時刻（最後に溜めた Update からの時間）
		pauses []time.Duration
		target temperature.MilliCelsius
		// wantKept 積分（内側の積分と trim）を残すか
		wantKept bool
	}{
		{name: "short pause keeps", pauses: []time.Duration{shortPause}, target: testTarget, wantKept: true},
		{name: "pause at limit keeps", pauses: []time.Duration{resumeWithin}, target: testTarget, wantKept: true},
		{
			name: "long pause forgets", pauses: []time.Duration{resumeWithin + time.Second},
			target: testTarget, wantKept: false,
		},
		{
			name: "target changed forgets", pauses: []time.Duration{shortPause},
			target: testTarget + temperature.Degree, wantKept: false,
		},
		{name: "clock went back forgets", pauses: []time.Duration{-time.Hour}, target: testTarget, wantKept: false},
		// 止めていた時間を測るのは Resume のあと最初の Update だけで、そのあと時刻が戻っても再開し直したとはみなさない
		{
			name: "clock went back after resumed keeps", pauses: []time.Duration{shortPause, shortPause - time.Hour},
			target: testTarget, wantKept: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, last := learning(time.Minute)
			if c.integral == 0 || c.trim == 0 {
				t.Fatalf("before Resume: integral = %d, trim = %d, want both > 0", c.integral, c.trim)
			}
			var wantIntegral, wantTrim int64
			if tt.wantKept {
				wantIntegral, wantTrim = c.integral, c.trim
			}

			c.Resume()
			if _, ok := c.WaterSetpoint(); ok {
				t.Error("WaterSetpoint() ok = true right after Resume, want false")
			}
			// Resume のあと最初の Update と時刻が戻った Update は経過時間 0 なので、残したなら積分は変わらない
			for _, pause := range tt.pauses {
				in := input(last+pause, testTarget, testTarget)
				in.Target = tt.target
				c.Update(in)
			}
			if c.integral != wantIntegral || c.trim != wantTrim {
				t.Errorf("integral, trim = %d, %d, want %d, %d", c.integral, c.trim, wantIntegral, wantTrim)
			}
		})
	}
}

func TestUpdateSakeCutoff(t *testing.T) {
	t.Parallel()

	// 水温プローブが湯から外れて低く読めても、酒が熱すぎれば Off にする
	water := 20 * temperature.Degree
	tests := []struct {
		name string
		sake temperature.MilliCelsius
		want timeprop.Permille
	}{
		{name: "just below cutoff", sake: testTarget + sakeCutoff - 1, want: timeprop.Full},
		{name: "at cutoff", sake: testTarget + sakeCutoff, want: timeprop.Off},
		{name: "above cutoff", sake: testTarget + 2*sakeCutoff, want: timeprop.Off},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var c Controller
			if got := c.Update(input(0, water, tt.sake)); got != tt.want {
				t.Errorf("Update(water %v, sake %v) = %d, want %d", water, tt.sake, got, tt.want)
			}
		})
	}
}

func TestUpdateTrim(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// sake 酒温（10 分続ける）
		sake temperature.MilliCelsius
		// waterOffset 水温を水温の目標からどれだけ下げるか（0 なら目標ちょうどでフル出力にならない、大きくするとフル出力になる）
		waterOffset temperature.MilliCelsius
		// startTrim 始める前の trim
		startTrim int64
		want      func(trim int64) bool
		wantText  string
	}{
		{
			name:     "below target in band builds up",
			sake:     testTarget - temperature.Degree,
			want:     func(trim int64) bool { return trim > 0 },
			wantText: "> 0",
		},
		{
			name:     "far below target does not build up",
			sake:     testTarget + trimAim - trimBand - 1,
			want:     func(trim int64) bool { return trim == 0 },
			wantText: "0",
		},
		{
			name:        "heater at full does not build up",
			sake:        testTarget - temperature.Degree,
			waterOffset: 10 * temperature.Degree,
			want:        func(trim int64) bool { return trim == 0 },
			wantText:    "0 (no windup while full)",
		},
		{
			name:      "above aim winds down",
			sake:      testTarget + temperature.Degree,
			startTrim: maxTrim(),
			want:      func(trim int64) bool { return trim < maxTrim() },
			wantText:  "< maxTrim",
		},
		{
			name:        "above aim winds down even at full",
			sake:        testTarget + temperature.Degree,
			waterOffset: 10 * temperature.Degree,
			startTrim:   maxTrim(),
			want:        func(trim int64) bool { return trim < maxTrim() },
			wantText:    "< maxTrim",
		},
		{
			name:     "above aim stays at zero",
			sake:     testTarget + temperature.Degree,
			want:     func(trim int64) bool { return trim == 0 },
			wantText: "0",
		},
		{
			name:      "long below is capped",
			sake:      testTarget - temperature.Degree,
			startTrim: maxTrim(),
			want:      func(trim int64) bool { return trim == maxTrim() },
			wantText:  "maxTrim",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := Controller{trim: tt.startTrim, learnedTarget: testTarget}
			for at := time.Duration(0); at < 10*time.Minute; at += testInterval {
				// 水温は水温の目標ちょうど（出力は積分分だけで Full にならない）か、そこから waterOffset 下げる
				water := c.waterTarget(testTarget, tt.sake) - tt.waterOffset
				c.Update(input(at, water, tt.sake))
			}
			if !tt.want(c.trim) {
				t.Errorf("trim = %d, want %s", c.trim, tt.wantText)
			}
		})
	}
}
