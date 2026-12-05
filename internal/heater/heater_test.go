package heater

import (
	"slices"
	"testing"
	"time"

	"github.com/tamachi-go/kandogo/internal/bath"
	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/timeprop"
)

const (
	testPeriod = 2 * time.Second
	// measureInterval 温度を測る間隔（cmd/kandogo と同じ 1 秒）
	measureInterval = time.Second
	nurukan         = 40 * temperature.Degree
)

// base テストの時刻の起点（値に意味はない）
func base() time.Time {
	return time.Date(2026, time.November, 26, 0, 0, 0, 0, time.UTC)
}

func newTestDriver(t *testing.T) *Driver {
	t.Helper()

	d, err := New(testPeriod)
	if err != nil {
		t.Fatalf("New(%v) error = %v", testPeriod, err)
	}
	return d
}

// status 止めておらず ON にしてよい、水温 water・酒温 sake の判定
func status(water, sake temperature.MilliCelsius) safety.Status {
	return safety.Status{
		HeatAllowed: true,
		Water:       safety.Reading{Temp: water, Valid: true},
		Sake:        safety.Reading{Temp: sake, Valid: true},
	}
}

func TestNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		period  time.Duration
		wantErr bool
	}{
		{name: "zero", period: 0, wantErr: true},
		{name: "positive", period: testPeriod, wantErr: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := New(tt.period); (err != nil) != tt.wantErr {
				t.Errorf("New(%v) error = %v, wantErr %v", tt.period, err, tt.wantErr)
			}
		})
	}
}

func TestUpdateGate(t *testing.T) {
	t.Parallel()

	// 酒も湯も冷たいので、ON にしてよければ bath はフル出力を返す
	cold := status(20*temperature.Degree, 20*temperature.Degree)
	notAllowed := cold
	notAllowed.HeatAllowed = false
	// HeatAllowed が true のまま理由だけ入っていても（呼び出し側の誤り）止める
	stopped := cold
	stopped.Reason = safety.WaterTooHot
	tooWarmSake := status(45*temperature.Degree, 45*temperature.Degree)

	tests := []struct {
		name    string
		running bool
		status  safety.Status
		want    Output
	}{
		{name: "selecting", running: false, status: cold, want: Output{On: false, Duty: timeprop.Off}},
		{name: "not allowed", running: true, status: notAllowed, want: Output{On: false, Duty: timeprop.Off}},
		{name: "stopped by safety", running: true, status: stopped, want: Output{On: false, Duty: timeprop.Off}},
		{name: "cold starts at full", running: true, status: cold, want: Output{On: true, Duty: timeprop.Full}},
		{name: "sake above target", running: true, status: tooWarmSake, want: Output{On: false, Duty: timeprop.Off}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := newTestDriver(t)
			got := d.Update(Input{Now: base(), Running: tt.running, Status: tt.status, Measured: true, Target: nurukan})
			if got != tt.want {
				t.Errorf("Update() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// bathSetpoint 新しい bath に目標 target で st の温度を 1 回渡したときに狙う水温の目標
func bathSetpoint(t *testing.T, st safety.Status, target temperature.MilliCelsius) temperature.MilliCelsius {
	t.Helper()

	var c bath.Controller
	return updatedSetpoint(t, &c, bath.Input{Now: base(), Target: target, Water: st.Water, Sake: st.Sake})
}

// resumedSetpoint bath に learn の温度を測る間隔ずつ n 回渡し、1 回分止めて Resume したあと、
// 止めてから gap 後に st の温度を渡したときに狙う水温の目標（目標は nurukan）
func resumedSetpoint(
	t *testing.T, learn safety.Status, n int, gap time.Duration, st safety.Status,
) temperature.MilliCelsius {
	t.Helper()

	var c bath.Controller
	now := base()
	for range n {
		c.Update(bath.Input{Now: now, Target: nurukan, Water: learn.Water, Sake: learn.Sake})
		now = now.Add(measureInterval)
	}
	c.Resume()
	in := bath.Input{Now: now.Add(measureInterval + gap), Target: nurukan, Water: st.Water, Sake: st.Sake}
	return updatedSetpoint(t, &c, in)
}

// updatedSetpoint c に in を渡したときに狙う水温の目標
func updatedSetpoint(t *testing.T, c *bath.Controller, in bath.Input) temperature.MilliCelsius {
	t.Helper()

	c.Update(in)
	setpoint, ok := c.WaterSetpoint()
	if !ok {
		t.Fatalf("bath.Controller.WaterSetpoint() ok = false for %+v", in)
	}
	return setpoint
}

func TestWaterSetpoint(t *testing.T) {
	t.Parallel()

	cold := status(20*temperature.Degree, 20*temperature.Degree)
	// 酒温が目標を少し超え、保温している
	holding := status(42*temperature.Degree, nurukan+temperature.Degree/2)
	// 酒温が目標を bath の sakeCutoff（3℃）より大きく超え、bath が水温の目標を決めずに Off にする
	sakeTooHot := status(45*temperature.Degree, nurukan+4*temperature.Degree)
	notAllowed := cold
	notAllowed.HeatAllowed = false
	stopped := cold
	stopped.HeatAllowed = false
	stopped.Reason = safety.RisingTooFast
	// 酒温が目標ちょうどで、bath の trim（水温の目標に足す積分）が溜まる
	near := status(42*temperature.Degree, nurukan)
	// trimSteps trim が水温の目標を目に見えて上げるまで near を渡す回数（測る間隔で 5 分）
	const trimSteps = int(5 * time.Minute / measureInterval)

	// step Update に 1 回渡す入力（時刻は測る間隔ずつ進める）
	type step struct {
		running  bool
		measured bool
		status   safety.Status
		// gap この入力の前に、測る間隔に加えて進める時間
		gap time.Duration
		// target 目標の酒温（0 なら nurukan）
		target temperature.MilliCelsius
	}
	run := func(st safety.Status) step { return step{running: true, measured: true, status: st} }
	// later 止めていた時間 gap のあとに、目標 target で st を渡して再開する
	later := func(st safety.Status, gap time.Duration, target temperature.MilliCelsius) step {
		return step{running: true, measured: true, status: st, gap: gap, target: target}
	}
	learnTrim := slices.Repeat([]step{run(near)}, trimSteps)
	// longPause bath が積分を残す時間（5 分）より長く止める
	const longPause = 10 * time.Minute
	another := nurukan + temperature.Degree
	idle := step{running: false, measured: true, status: cold}
	unmeasured := step{running: true, measured: false, status: cold}

	tests := []struct {
		name  string
		steps []step
		// want wantOK が true のときだけ比べる（false のときの値は使わない）
		want   temperature.MilliCelsius
		wantOK bool
	}{
		{name: "before update", steps: nil, wantOK: false},
		{name: "selecting", steps: []step{idle}, wantOK: false},
		{name: "heating", steps: []step{run(cold)}, want: bathSetpoint(t, cold, nurukan), wantOK: true},
		{name: "holding", steps: []step{run(holding)}, want: bathSetpoint(t, holding, nurukan), wantOK: true},
		// 運転を始めて bath を Resume したが、まだ測っていないので目標を決めていない
		{name: "started before measuring", steps: []step{unmeasured}, wantOK: false},
		// 測っていない回は bath を進めないので、その回に別の温度を渡しても前に測った回の目標のまま
		{
			name:   "keeps setpoint until next measurement",
			steps:  []step{run(cold), {running: true, measured: false, status: holding}},
			want:   bathSetpoint(t, cold, nurukan),
			wantOK: true,
		},
		{name: "sake cutoff while heating", steps: []step{run(cold), run(sakeTooHot)}, wantOK: false},
		{name: "not allowed after heating", steps: []step{run(cold), run(notAllowed)}, wantOK: false},
		{name: "stopped by safety after heating", steps: []step{run(cold), run(stopped)}, wantOK: false},
		{name: "aborted after heating", steps: []step{run(cold), idle}, wantOK: false},
		// 理由のない不許可で短く止めただけなら、止める前に溜めた trim を持ち越す
		{
			name:   "resumed after not allowed",
			steps:  append(slices.Clone(learnTrim), run(notAllowed), run(cold)),
			want:   resumedSetpoint(t, near, trimSteps, 0, cold),
			wantOK: true,
		},
		// safety が止めたあとに確かめて再開した印は、その再開で消える（次に短く止めたときは trim を持ち越す）
		{
			name:   "resumed after not allowed, following a cleared safety stop",
			steps:  append(append([]step{run(stopped), idle}, learnTrim...), run(notAllowed), run(cold)),
			want:   resumedSetpoint(t, near, trimSteps, 0, cold),
			wantOK: true,
		},
		// 長く止めたとき・目標を変えたとき・safety が理由を付けて止めたあとは trim を持ち越さず、新しい bath と同じ目標になる
		{
			name:   "resumed after long pause",
			steps:  append(slices.Clone(learnTrim), idle, later(cold, longPause, 0)),
			want:   bathSetpoint(t, cold, nurukan),
			wantOK: true,
		},
		{
			name:   "resumed with another target",
			steps:  append(slices.Clone(learnTrim), idle, later(cold, 0, another)),
			want:   bathSetpoint(t, cold, another),
			wantOK: true,
		},
		{
			name:   "resumed after stopped by safety",
			steps:  append(slices.Clone(learnTrim), run(stopped), idle, run(cold)),
			want:   bathSetpoint(t, cold, nurukan),
			wantOK: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := newTestDriver(t)
			now := base()
			for _, s := range tt.steps {
				now = now.Add(s.gap)
				target := nurukan
				if s.target != 0 {
					target = s.target
				}
				d.Update(Input{Now: now, Running: s.running, Status: s.status, Measured: s.measured, Target: target})
				now = now.Add(measureInterval)
			}
			got, ok := d.WaterSetpoint()
			if ok != tt.wantOK || (ok && got != tt.want) {
				t.Errorf("WaterSetpoint() = %v, %t, want %v, %t", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestUpdateWaitsForMeasurement(t *testing.T) {
	t.Parallel()

	cold := status(20*temperature.Degree, 20*temperature.Degree)
	notAllowed := cold
	notAllowed.HeatAllowed = false

	tests := []struct {
		name string
		// before 先に渡す入力（測り終えた回として渡す）
		before []safety.Status
	}{
		{name: "start", before: nil},
		{name: "resume after not allowed", before: []safety.Status{cold, notAllowed}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := newTestDriver(t)
			now := base()
			for _, st := range tt.before {
				d.Update(Input{Now: now, Running: true, Status: st, Measured: true, Target: nurukan})
				now = now.Add(testPeriod)
			}
			// 測っていない回は前の出力率を使わず OFF のまま待つ
			if got := d.Update(Input{Now: now, Running: true, Status: cold, Measured: false, Target: nurukan}); got.On {
				t.Errorf("Update() before measuring = %+v, want off", got)
			}
		})
	}
}

func TestUpdateResumesBath(t *testing.T) {
	t.Parallel()

	// 酒温が目標の少し下で、bath の積分が溜まる状況
	near := status(41*temperature.Degree, 39*temperature.Degree)
	notAllowed := near
	notAllowed.HeatAllowed = false
	faulted := notAllowed
	faulted.Reason = safety.NotRising
	const (
		warmUp    = 5 * time.Minute
		shortStop = testPeriod
		// longStop bath が積分を残す時間（5 分）より長く止める
		longStop = 10 * time.Minute
	)

	// pause 止めている間に Update に渡す、操作画面の状態と safety の判定
	type pause struct {
		running bool
		status  safety.Status
	}
	aborted := []pause{{running: false, status: near}}

	tests := []struct {
		name string
		// pauses 止めている間に測る間隔ずつ渡す入力
		pauses []pause
		// stop 最後の pauses から再開するまでの時間
		stop time.Duration
		// resumeTarget 再開したときの目標
		resumeTarget temperature.MilliCelsius
		// wantFresh 再開したときの出力率が、積分を持たない新しい Driver と同じになるか（false なら積分が残って高くなる）
		wantFresh bool
	}{
		// 理由のない一時的な不許可（読めないなど）は、手動で止めたときと同じく積分を残す
		{
			name: "safety did not allow briefly", pauses: []pause{{running: true, status: notAllowed}},
			stop: shortStop, resumeTarget: nurukan,
		},
		{name: "aborted then restarted soon", pauses: aborted, stop: shortStop, resumeTarget: nurukan},
		{name: "aborted for long", pauses: aborted, stop: longStop, resumeTarget: nurukan, wantFresh: true},
		{
			name: "restarted with another target", pauses: aborted, stop: shortStop,
			resumeTarget: nurukan + temperature.Degree, wantFresh: true,
		},
		// safety が理由を付けて止める → 操作画面が Stopped → 確かめて（ClearFault）理由が消える → 再開
		{
			name: "stopped by safety, cleared, then restarted",
			pauses: []pause{
				{running: true, status: faulted},
				{running: false, status: faulted},
				{running: false, status: near},
			},
			stop: shortStop, resumeTarget: nurukan, wantFresh: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := newTestDriver(t)
			now := base()
			for at := time.Duration(0); at < warmUp; at += measureInterval {
				d.Update(Input{Now: now.Add(at), Running: true, Status: near, Measured: true, Target: nurukan})
			}
			now = now.Add(warmUp)
			for _, p := range tt.pauses {
				d.Update(Input{Now: now, Running: p.running, Status: p.status, Measured: true, Target: nurukan})
				now = now.Add(measureInterval)
			}

			resumeAt := now.Add(tt.stop)
			d.Update(Input{Now: resumeAt, Running: true, Status: near, Measured: true, Target: tt.resumeTarget})
			fresh := newTestDriver(t)
			fresh.Update(Input{Now: resumeAt, Running: true, Status: near, Measured: true, Target: tt.resumeTarget})
			// 上げた出力率は次の周期から使うので、1 周期進めて比べる
			next := resumeAt.Add(testPeriod)
			got := d.Update(Input{Now: next, Running: true, Status: near, Measured: false, Target: tt.resumeTarget})
			want := fresh.Update(Input{Now: next, Running: true, Status: near, Measured: false, Target: tt.resumeTarget})
			if tt.wantFresh && got != want {
				t.Errorf("Update() after resume = %+v, want %+v (same as a fresh Driver)", got, want)
			}
			if !tt.wantFresh && got.Duty <= want.Duty {
				t.Errorf("Update() after resume = %+v, want duty > %d (a fresh Driver, without the integral)", got, want.Duty)
			}
		})
	}
}

func TestUpdateStopsMidCycle(t *testing.T) {
	t.Parallel()

	cold := status(20*temperature.Degree, 20*temperature.Degree)
	notAllowed := cold
	notAllowed.HeatAllowed = false
	stopped := cold
	stopped.HeatAllowed = false
	stopped.Reason = safety.RisingTooFast
	// HeatAllowed が true のまま理由だけ入っていても止める
	reasonOnly := cold
	reasonOnly.Reason = safety.WaterSensorFault
	// midCycle フル出力の周期の途中（ON の間）
	const midCycle = 700 * time.Millisecond

	tests := []struct {
		name    string
		running bool
		status  safety.Status
	}{
		{name: "not allowed", running: true, status: notAllowed},
		{name: "stopped by safety", running: true, status: stopped},
		{name: "reason without not allowed", running: true, status: reasonOnly},
		{name: "aborted", running: false, status: cold},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := newTestDriver(t)
			// 最初の Update で base から Full の周期が始まり、testPeriod 後の次の周期も Full で ON になる
			d.Update(Input{Now: base(), Running: true, Status: cold, Measured: true, Target: nurukan})
			on := base().Add(testPeriod)
			full := Output{On: true, Duty: timeprop.Full}
			if got := d.Update(Input{Now: on, Running: true, Status: cold, Target: nurukan}); got != full {
				t.Fatalf("Update() at full = %+v, want %+v", got, full)
			}
			// 周期の途中でも、その呼び出しで OFF にする
			mid := on.Add(midCycle)
			want := Output{On: false, Duty: timeprop.Off}
			in := Input{Now: mid, Running: tt.running, Status: tt.status, Target: nurukan}
			if got := d.Update(in); got != want {
				t.Errorf("Update() mid cycle = %+v, want %+v", got, want)
			}
		})
	}
}
