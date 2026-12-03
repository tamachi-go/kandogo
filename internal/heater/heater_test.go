package heater

import (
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

func TestWaterSetpoint(t *testing.T) {
	t.Parallel()

	cold := status(20*temperature.Degree, 20*temperature.Degree)
	notAllowed := cold
	notAllowed.HeatAllowed = false
	// 同じ入力を渡した bath が狙う水温の目標
	var fresh bath.Controller
	fresh.Update(bath.Input{Now: base(), Target: nurukan, Water: cold.Water, Sake: cold.Sake})
	coldSetpoint, _ := fresh.WaterSetpoint()

	tests := []struct {
		name string
		// running / statuses 順に Update に渡す入力（測り終えた回として渡す）
		running  bool
		statuses []safety.Status
		want     temperature.MilliCelsius
		wantOK   bool
	}{
		{name: "before update", running: true, statuses: nil, want: 0, wantOK: false},
		{name: "selecting", running: false, statuses: []safety.Status{cold}, want: 0, wantOK: false},
		{name: "heating", running: true, statuses: []safety.Status{cold}, want: coldSetpoint, wantOK: true},
		{
			name:     "not allowed after heating",
			running:  true,
			statuses: []safety.Status{cold, notAllowed},
			want:     0,
			wantOK:   false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := newTestDriver(t)
			now := base()
			for _, st := range tt.statuses {
				d.Update(Input{Now: now, Running: tt.running, Status: st, Measured: true, Target: nurukan})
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

func TestUpdateResetsBathOnResume(t *testing.T) {
	t.Parallel()

	// 酒温が目標の少し下で、bath の積分が溜まる状況
	near := status(41*temperature.Degree, 39*temperature.Degree)
	notAllowed := near
	notAllowed.HeatAllowed = false
	const warmUp = 5 * time.Minute

	tests := []struct {
		name  string
		pause safety.Status
		// running 止めている間の操作画面の状態
		running bool
	}{
		{name: "safety did not allow", pause: notAllowed, running: true},
		{name: "aborted then restarted", pause: near, running: false},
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
			d.Update(Input{Now: now, Running: tt.running, Status: tt.pause, Measured: true, Target: nurukan})

			// 再開したときの出力率は、積分を持たない新しい Driver と同じになる
			resumeAt := now.Add(testPeriod)
			d.Update(Input{Now: resumeAt, Running: true, Status: near, Measured: true, Target: nurukan})
			fresh := newTestDriver(t)
			fresh.Update(Input{Now: resumeAt, Running: true, Status: near, Measured: true, Target: nurukan})
			// 上げた出力率は次の周期から使うので、1 周期進めて比べる
			next := resumeAt.Add(testPeriod)
			got := d.Update(Input{Now: next, Running: true, Status: near, Measured: false, Target: nurukan})
			want := fresh.Update(Input{Now: next, Running: true, Status: near, Measured: false, Target: nurukan})
			if got != want {
				t.Errorf("Update() after resume = %+v, want %+v (same as a fresh Driver)", got, want)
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
