package eta

import (
	"math"
	"testing"
	"time"

	"github.com/tamachi-go/kandogo/internal/temperature"
)

const (
	// measureInterval 酒温を測る間隔（cmd/kandogo と同じ 1 秒）
	measureInterval = time.Second
	atsukan         = 50 * temperature.Degree
	jokan           = 45 * temperature.Degree
	startSake       = 40 * temperature.Degree
	// steadyRise 1 秒ごとの上がり方（0.6℃/分）
	steadyRise = 10 * temperature.MilliCelsius(1)
	// waterAbove ヒーターで温め続けているときの、酒温に対する水温の差
	waterAbove = 3 * temperature.Degree
	// settled 一定の上がり方で、見込みを出し始める加熱からの時間（minSpan で初めて見積もれ、minStreak 回続いたとき）
	settled = minSpan + (minStreak-1)*sampleInterval
)

// base テストの時刻の起点（値に意味はない）
func base() time.Time {
	return time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC)
}

// run 加熱を始めてから from 以上 until 未満の間、測る間隔ごとに目標 target と sakeAt の酒温、waterAt の水温を渡す
//
// waterAt が nil なら、水温は酒温より waterAbove だけ高いまま一緒に上がる（ヒーターで温め続けている）
type run struct {
	from, until time.Duration
	target      temperature.MilliCelsius
	sakeAt      func(elapsed time.Duration) temperature.MilliCelsius
	waterAt     func(elapsed time.Duration) temperature.MilliCelsius
}

// add r の時刻 elapsed の温度を e に渡す
func (r run) add(e *Estimator, elapsed time.Duration) {
	sake := r.sakeAt(elapsed)
	water := sake + waterAbove
	if r.waterAt != nil {
		water = r.waterAt(elapsed)
	}
	e.Add(base().Add(elapsed), r.target, sake, water)
}

// addSteady 加熱を始めてから until まで（until を含む）、目標 atsukan に向けて steadyRise で上がる温度を e に渡す
func addSteady(e *Estimator, until time.Duration) {
	r := run{target: atsukan, sakeAt: linear(startSake, steadyRise)}
	for elapsed := time.Duration(0); elapsed <= until; elapsed += measureInterval {
		r.add(e, elapsed)
	}
}

// seconds d の秒数を、温度に掛けられるよう MilliCelsius の型で返す（int32 に収まらない値は端に寄せる）
func seconds(d time.Duration) temperature.MilliCelsius {
	return temperature.MilliCelsius(min(max(int64(d/time.Second), math.MinInt32), math.MaxInt32))
}

// linear 加熱を始めたときに from で、1 秒ごとに perSecond ずつ変わる酒温
func linear(from, perSecond temperature.MilliCelsius) func(time.Duration) temperature.MilliCelsius {
	return func(elapsed time.Duration) temperature.MilliCelsius {
		return from + perSecond*seconds(elapsed)
	}
}

// delayed after までは from のままで、そのあと 1 秒ごとに perSecond ずつ上がる酒温（加熱を始めた直後の遅れ）
func delayed(
	from, perSecond temperature.MilliCelsius, after time.Duration,
) func(time.Duration) temperature.MilliCelsius {
	return func(elapsed time.Duration) temperature.MilliCelsius {
		return linear(from, perSecond)(max(elapsed-after, 0))
	}
}

func TestEstimatorLeft(t *testing.T) {
	t.Parallel()

	steady := linear(startSake, steadyRise)
	tests := []struct {
		name      string
		runs      []run
		want      time.Duration
		wantKnown bool
	}{
		{name: "nothing recorded", wantKnown: false},
		{
			name:      "too soon after start",
			runs:      []run{{until: minSpan - measureInterval, target: atsukan, sakeAt: steady}},
			wantKnown: false,
		},
		{
			// 360 秒で 43.6℃、0.6℃/分で釣り合う温度までの差は 0.6 × 90 = 54℃、
			// 残り 6.4℃ は −90 × ln(1 − 6.4/54) ≒ 11.4 分、1.05 倍で 715 秒を切り上げる
			name:      "steady rise",
			runs:      []run{{until: settled + measureInterval, target: atsukan, sakeAt: steady}},
			want:      12 * time.Minute,
			wantKnown: true,
		},
		{
			// minSpan で見積もれても、minStreak 回続くまでは出さない
			name:      "steady rise at min span",
			runs:      []run{{until: minSpan + measureInterval, target: atsukan, sakeAt: steady}},
			wantKnown: false,
		},
		{
			// 720 秒で 47.2℃、残り 2.8℃ は 1.05 倍して 302 秒を切り上げる
			name:      "keeps only the window",
			runs:      []run{{until: 2*settled + measureInterval, target: atsukan, sakeAt: steady}},
			want:      6 * time.Minute,
			wantKnown: true,
		},
		{
			// 360 秒で 44.98℃、残り 0.02℃ でも 0 分とは出さない
			name: "just below target is one minute",
			runs: []run{{
				until: settled + measureInterval, target: jokan, sakeAt: linear(jokan-steadyRise*seconds(settled)-20, steadyRise),
			}},
			want:      time.Minute,
			wantKnown: true,
		},
		{
			name: "not rising",
			runs: []run{{
				until: settled + measureInterval, target: atsukan, sakeAt: linear(startSake, 0),
			}},
			wantKnown: false,
		},
		{
			name: "falling",
			runs: []run{{
				until: settled + measureInterval, target: atsukan, sakeAt: linear(startSake, -steadyRise),
			}},
			wantKnown: false,
		},
		{
			// 0.03℃/分は minRiseMilliPerMinute より小さい（残り 1℃ なら約 44 分で maxLeft より短いが、それでも出さない）
			name: "rising too slowly",
			runs: []run{{
				until:  settled + measureInterval,
				target: startSake + seconds(settled)/2 + temperature.Degree,
				sakeAt: func(elapsed time.Duration) temperature.MilliCelsius {
					return startSake + seconds(elapsed)/2
				},
			}},
			wantKnown: false,
		},
		{
			// 0.06℃/分は minRiseMilliPerMinute より大きい（釣り合う温度までの差 5.4℃、残り 2℃ は 1.05 倍して 2623 秒を切り上げる）
			name: "rising just fast enough",
			runs: []run{{
				until:  settled + measureInterval,
				target: startSake + seconds(settled) + 2*temperature.Degree,
				sakeAt: linear(startSake, 1),
			}},
			want:      44 * time.Minute,
			wantKnown: true,
		},
		{
			// 始めてから 150 秒は動かず、そのあと上がり始めた（後半の上がり方が全体よりずっと大きい）
			name: "still speeding up after start",
			runs: []run{{
				until: settled + measureInterval, target: atsukan, sakeAt: delayed(startSake, steadyRise, window/2),
			}},
			wantKnown: false,
		},
		{
			// 遅れのあと上がり方が落ち着けば見積もる（720 秒で 45.7℃、残り 4.3℃ は 1.05 倍して 471 秒）
			name: "settled after the delay",
			runs: []run{{
				until: 2*settled + measureInterval, target: atsukan, sakeAt: delayed(startSake, steadyRise, window/2),
			}},
			want:      8 * time.Minute,
			wantKnown: true,
		},
		{
			// 後半は上がり方が半分に鈍った（後半の上がり方が全体の decelPercent 以下）
			name: "slowing down",
			runs: []run{{
				until:  settled + measureInterval,
				target: atsukan,
				sakeAt: func(elapsed time.Duration) temperature.MilliCelsius {
					half := window / 2
					return linear(startSake, steadyRise)(min(elapsed, half)) + steadyRise/2*seconds(max(elapsed-half, 0))
				},
			}},
			wantKnown: false,
		},
		{
			// 給湯器のお湯から始めた直後のように、水温が上がらず酒温だけ上がっている
			name: "water not rising",
			runs: []run{{
				until: settled + measureInterval, target: atsukan, sakeAt: steady, waterAt: linear(startSake+waterAbove, 0),
			}},
			wantKnown: false,
		},
		{
			name: "water falling",
			runs: []run{{
				until:   settled + measureInterval,
				target:  atsukan,
				sakeAt:  steady,
				waterAt: linear(startSake+2*waterAbove, -steadyRise/2),
			}},
			wantKnown: false,
		},
		{
			// 水温が酒温の 0.4 倍の速さでしか上がらない（waterFollowPercent 以下）
			name: "water rising too slowly",
			runs: []run{{
				until:   settled + measureInterval,
				target:  atsukan,
				sakeAt:  steady,
				waterAt: linear(startSake+waterAbove, steadyRise*4/10),
			}},
			wantKnown: false,
		},
		{
			// 目標の近くで水温の目標が下がり、水温が酒温より遅く（waterFollowPercent より速く）上がるときは見積もる
			name: "water rising slower than sake",
			runs: []run{{
				until:   settled + measureInterval,
				target:  atsukan,
				sakeAt:  steady,
				waterAt: linear(startSake+waterAbove, steadyRise*6/10),
			}},
			want:      12 * time.Minute,
			wantKnown: true,
		},
		{
			name: "target changed",
			runs: []run{
				{until: settled + measureInterval, target: atsukan, sakeAt: steady},
				{from: settled + measureInterval, until: settled + 2*measureInterval, target: jokan, sakeAt: steady},
			},
			wantKnown: false,
		},
		{
			// 止めていた 1 分の前の記録も window の中なら使う（湯の熱で、止めている間も酒温は同じように上がった）
			// 420 秒で 44.2℃、残り 5.8℃ は 1.05 倍して 644 秒を切り上げる
			name: "short stop keeps the history",
			runs: []run{
				{until: settled + measureInterval, target: atsukan, sakeAt: steady},
				{from: settled + time.Minute, until: settled + time.Minute + measureInterval, target: atsukan, sakeAt: steady},
			},
			want:      11 * time.Minute,
			wantKnown: true,
		},
		{
			// 止めている間に酒温が上がらなかったときは、後半の上がり方が鈍って見えるので見積もらない
			name: "short stop without rise",
			runs: []run{
				{until: settled + measureInterval, target: atsukan, sakeAt: steady},
				{
					from: settled + time.Minute, until: settled + time.Minute + measureInterval,
					target: atsukan, sakeAt: linear(startSake+steadyRise*seconds(settled), 0),
				},
			},
			wantKnown: false,
		},
		{
			name: "long stop drops the history",
			runs: []run{
				{until: settled + measureInterval, target: atsukan, sakeAt: steady},
				{from: 3 * window, until: 3*window + measureInterval, target: atsukan, sakeAt: steady},
			},
			wantKnown: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var e Estimator
			var now time.Time
			for _, r := range tt.runs {
				for elapsed := r.from; elapsed < r.until; elapsed += measureInterval {
					now = base().Add(elapsed)
					r.add(&e, elapsed)
				}
			}
			got, known := e.Left(now)
			if known != tt.wantKnown || (known && got != tt.want) {
				t.Errorf("Left() = %v, %v, want %v, %v", got, known, tt.want, tt.wantKnown)
			}
		})
	}
}

func TestEstimatorLeftStale(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		after     time.Duration
		wantKnown bool
	}{
		{name: "just recorded", after: 0, wantKnown: true},
		{name: "at stale limit", after: staleAfter, wantKnown: true},
		{name: "stale", after: staleAfter + time.Second, wantKnown: false},
		// 時刻が最後の記録より前に戻ったら、未来の記録による見込みを出さない
		{name: "clock went back", after: -time.Second, wantKnown: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var e Estimator
			// settled ちょうどが最後の記録
			addSteady(&e, settled)
			if _, known := e.Left(base().Add(settled + tt.after)); known != tt.wantKnown {
				t.Errorf("Left() known = %v %v after the last record, want %v", known, tt.after, tt.wantKnown)
			}
		})
	}
}

func TestSettle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		shown      time.Duration
		shownKnown bool
		next       time.Duration
		nextKnown  bool
		want       time.Duration
		wantKnown  bool
	}{
		{name: "first estimate", next: 43 * time.Minute, nextKnown: true, want: 43 * time.Minute, wantKnown: true},
		{name: "unknown", shown: 43 * time.Minute, shownKnown: true, want: 0, wantKnown: false},
		{
			name: "decrease shows at once", shown: 43 * time.Minute, shownKnown: true,
			next: 42 * time.Minute, nextKnown: true, want: 42 * time.Minute, wantKnown: true,
		},
		{
			name: "same", shown: 43 * time.Minute, shownKnown: true,
			next: 43 * time.Minute, nextKnown: true, want: 43 * time.Minute, wantKnown: true,
		},
		{
			name: "small increase keeps the shown", shown: 43 * time.Minute, shownKnown: true,
			next: 44 * time.Minute, nextKnown: true, want: 43 * time.Minute, wantKnown: true,
		},
		{
			name: "increase by hysteresis shows", shown: 43 * time.Minute, shownKnown: true,
			next: 43*time.Minute + riseHysteresis, nextKnown: true, want: 43*time.Minute + riseHysteresis, wantKnown: true,
		},
		{
			// -- から戻ったときは前の値を使わない
			name: "after unknown", shown: 43 * time.Minute, shownKnown: false,
			next: 44 * time.Minute, nextKnown: true, want: 44 * time.Minute, wantKnown: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, known := settle(tt.shown, tt.shownKnown, tt.next, tt.nextKnown)
			if got != tt.want || known != tt.wantKnown {
				t.Errorf("settle(%v, %v, %v, %v) = %v, %v, want %v, %v",
					tt.shown, tt.shownKnown, tt.next, tt.nextKnown, got, known, tt.want, tt.wantKnown)
			}
		})
	}
}

// TestEstimatorHysteresis 一定の上がり方で settled まで記録し、出している見込みを shown にしたあと、
// 加熱を始めてから addAt の温度を渡したときに出す見込みを確かめる
func TestEstimatorHysteresis(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		shown time.Duration
		addAt time.Duration
		want  time.Duration
	}{
		{
			// 390 秒で 43.9℃、残り 6.1℃ は 1.05 倍して 680 秒を切り上げて 12 分（1 分しか増えない）
			name:  "keeps the shown on small rise",
			shown: 11 * time.Minute, addAt: settled + sampleInterval, want: 11 * time.Minute,
		},
		{
			name:  "shows a rise by hysteresis",
			shown: 10 * time.Minute, addAt: settled + sampleInterval, want: 12 * time.Minute,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var e Estimator
			addSteady(&e, settled)
			e.left = tt.shown
			run{target: atsukan, sakeAt: linear(startSake, steadyRise)}.add(&e, tt.addAt)
			got, known := e.Left(base().Add(tt.addAt))
			if !known || got != tt.want {
				t.Errorf("Left() = %v, %v, want %v, true", got, known, tt.want)
			}
		})
	}
}

// TestEstimatorEstimate 見込みを出すかを決める前の見積もり（maxLeft の境目と届かないとき）を確かめる
func TestEstimatorEstimate(t *testing.T) {
	t.Parallel()

	headroomAtOneMilliPerSecond := temperature.MilliCelsius(lossTimeConstant / time.Second)

	tests := []struct {
		name      string
		gap       temperature.MilliCelsius
		want      time.Duration
		wantKnown bool
	}{
		// 1 m℃/秒で残り 3.495℃ は 1.05 倍して 5907.7 秒で、切り上げてちょうど maxLeft
		{name: "max", gap: 3495, want: maxLeft, wantKnown: true},
		// 1 m℃/秒で残り 3.52℃ は 1.05 倍して 5982.6 秒で、切り上げると 100 分になり maxLeft を超える
		{name: "longer than max", gap: 3520, wantKnown: false},
		// 1 m℃/秒で釣り合う温度までの差（1 m℃/秒 × lossTimeConstant）以上は届かない（時間を 0 として 1 分と出さない）
		{name: "headroom", gap: headroomAtOneMilliPerSecond, wantKnown: false},
		{name: "beyond headroom", gap: headroomAtOneMilliPerSecond + temperature.Degree, wantKnown: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var e Estimator
			sake := linear(startSake, 1)
			r := run{target: sake(window) + tt.gap, sakeAt: sake}
			for elapsed := time.Duration(0); elapsed <= window; elapsed += measureInterval {
				r.add(&e, elapsed)
			}
			got, known := e.estimate()
			if known != tt.wantKnown || (known && got != tt.want) {
				t.Errorf("estimate() = %v, %v, want %v, %v", got, known, tt.want, tt.wantKnown)
			}
		})
	}
}

// TestEstimatorConfirm 見積もれた回を数え、minStreak 回続いたときだけ出すことを確かめる
func TestEstimatorConfirm(t *testing.T) {
	t.Parallel()

	const (
		ok = true
		ng = false
	)
	tests := []struct {
		name   string
		knowns []bool
		want   []bool
	}{
		{
			name:   "shows at the min streak",
			knowns: []bool{ok, ok, ok, ok, ok, ok},
			want:   []bool{ng, ng, ng, ng, ok, ok},
		},
		{
			name:   "counts again after unknown",
			knowns: []bool{ok, ok, ok, ok, ok, ng, ok, ok, ok, ok, ok},
			want:   []bool{ng, ng, ng, ng, ok, ng, ng, ng, ng, ng, ok},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var e Estimator
			for i, known := range tt.knowns {
				if got := e.confirm(known); got != tt.want[i] {
					t.Errorf("confirm() #%d = %v, want %v", i, got, tt.want[i])
				}
			}
		})
	}
}

// TestEstimatorStreak 一定の上がり方で、見込みを出し始めるまでと、記録が古くなったあとに数え直すことを確かめる
func TestEstimatorStreak(t *testing.T) {
	t.Parallel()

	// resumed 最後の記録から staleAfter より長くあけて、記録し直し始める時間
	resumed := settled + 3*sampleInterval
	tests := []struct {
		name string
		// runs 一定の上がり方で記録する、加熱を始めてからの時間（from 以上 until 以下）
		runs      [][2]time.Duration
		wantKnown bool
	}{
		{name: "one before the min streak", runs: [][2]time.Duration{{0, settled - sampleInterval}}, wantKnown: false},
		{name: "at the min streak", runs: [][2]time.Duration{{0, settled}}, wantKnown: true},
		{
			// 最後の記録から staleAfter より長くあいたので、そこから minStreak 回続くまでは出さない
			name:      "one before the min streak after stale",
			runs:      [][2]time.Duration{{0, settled}, {resumed, resumed + (minStreak-2)*sampleInterval}},
			wantKnown: false,
		},
		{
			name:      "at the min streak after stale",
			runs:      [][2]time.Duration{{0, settled}, {resumed, resumed + (minStreak-1)*sampleInterval}},
			wantKnown: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var e Estimator
			r := run{target: atsukan, sakeAt: linear(startSake, steadyRise)}
			var last time.Duration
			for _, span := range tt.runs {
				for elapsed := span[0]; elapsed <= span[1]; elapsed += measureInterval {
					r.add(&e, elapsed)
					last = elapsed
				}
			}
			if _, known := e.Left(base().Add(last)); known != tt.wantKnown {
				t.Errorf("Left() known = %v, want %v", known, tt.wantKnown)
			}
		})
	}
}

func TestEstimatorTimeGoesBack(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		back time.Duration
	}{
		{name: "one second", back: time.Second},
		{name: "one hour", back: time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var e Estimator
			addSteady(&e, settled)
			if _, known := e.Left(base().Add(settled)); !known {
				t.Fatal("Left() is unknown before time goes back")
			}
			back := base().Add(settled - tt.back)
			sake := linear(startSake, steadyRise)(settled)
			e.Add(back, atsukan, sake, sake+waterAbove)
			if got, known := e.Left(back); known {
				t.Errorf("Left() after time went back = %v, true, want unknown", got)
			}
		})
	}
}

func TestEstimatorReset(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		span time.Duration
	}{
		{name: "known", span: settled},
		{name: "unknown", span: time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var e Estimator
			addSteady(&e, tt.span)
			e.Reset()
			if got, known := e.Left(base().Add(tt.span)); known || got != 0 {
				t.Errorf("Left() after Reset = %v, %v, want 0, false", got, known)
			}
		})
	}
}

func TestCeilMinute(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   time.Duration
		want time.Duration
	}{
		{name: "zero is one minute", in: 0, want: time.Minute},
		{name: "a second", in: time.Second, want: time.Minute},
		{name: "exact", in: 3 * time.Minute, want: 3 * time.Minute},
		{name: "just over", in: 3*time.Minute + time.Second, want: 4 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := ceilMinute(tt.in); got != tt.want {
				t.Errorf("ceilMinute(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestSlopeTimeToRise(t *testing.T) {
	t.Parallel()

	// 0.6℃/分（10 m℃/秒）、釣り合う温度までの差は 0.6 × 90 = 54℃
	steady := slope{rise: 10, span: 1}
	tests := []struct {
		name      string
		s         slope
		gap       temperature.MilliCelsius
		want      time.Duration
		wantReach bool
	}{
		{name: "zero gap", s: steady, gap: 0, want: 0, wantReach: true},
		// 小さな差ではそのまま割った値（10 秒）とほぼ同じ
		{name: "small gap", s: steady, gap: 100, want: 10 * time.Second, wantReach: true},
		// 釣り合う温度までの差の半分は −90 × ln(1/2) ≒ 62.4 分（そのまま割ると 45 分）
		{name: "half of headroom", s: steady, gap: 27 * temperature.Degree, want: 3743 * time.Second, wantReach: true},
		{name: "headroom", s: steady, gap: 54 * temperature.Degree, wantReach: false},
		{name: "beyond headroom", s: steady, gap: 60 * temperature.Degree, wantReach: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, reach := tt.s.timeToRise(tt.gap)
			if reach != tt.wantReach || (reach && got.Round(time.Second) != tt.want) {
				t.Errorf("timeToRise(%v) = %v, %v, want %v, %v", tt.gap, got, reach, tt.want, tt.wantReach)
			}
		})
	}
}
