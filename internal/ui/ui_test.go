package ui

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/tamachi-go/kandogo/internal/bath"
	"github.com/tamachi-go/kandogo/internal/debounce"
	"github.com/tamachi-go/kandogo/internal/preset"
	"github.com/tamachi-go/kandogo/internal/quadrature"
	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/temperature"
)

// startTime テストで使う起動時刻を返す（グローバル変数を避けるため関数にしている）
func startTime() time.Time {
	return time.Date(2026, time.November, 18, 0, 0, 0, 0, time.UTC)
}

// event 起動からの経過時間 after に Machine へ渡す入力 1 つ
type event struct {
	after time.Duration
	apply func(m *Machine, now time.Time) Action
}

func rotate(step quadrature.Step) event {
	return event{apply: func(m *Machine, _ time.Time) Action {
		m.Rotate(step)
		return NoAction
	}}
}

func rotateTimes(step quadrature.Step, count int) []event {
	return slices.Repeat([]event{rotate(step)}, count)
}

func press(after time.Duration) event {
	return event{after: after, apply: func(m *Machine, now time.Time) Action {
		return m.Button(debounce.Change{Active: true, Since: now})
	}}
}

func release(after time.Duration) event {
	return event{after: after, apply: func(m *Machine, now time.Time) Action {
		return m.Button(debounce.Change{Active: false, Since: now})
	}}
}

func tick(after time.Duration) event {
	return event{after: after, apply: func(m *Machine, now time.Time) Action {
		return m.Tick(now)
	}}
}

func sake(after time.Duration, t temperature.MilliCelsius) event {
	return event{after: after, apply: func(m *Machine, now time.Time) Action {
		return m.UpdateSake(now, t)
	}}
}

func water(after time.Duration, t temperature.MilliCelsius) event {
	return event{after: after, apply: func(m *Machine, _ time.Time) Action {
		m.UpdateWater(t)
		return NoAction
	}}
}

func holdingWarning(warning bool) event {
	return event{apply: func(m *Machine, _ time.Time) Action {
		return m.UpdateHolding(warning)
	}}
}

// stop 異常 f で止める（buttonHeld はそのときのボタンの押下状態）
func stop(after time.Duration, f Fault, buttonHeld bool) event {
	return event{after: after, apply: func(m *Machine, _ time.Time) Action {
		return m.Stop(f, buttonHeld)
	}}
}

// result events を順に渡したあとの Machine の様子
type result struct {
	state State
	name  string
	// actions NoAction 以外の戻り値を順に並べたもの
	actions []Action
}

func run(buttonHeld bool, events []event) (result, *Machine) {
	start := startTime()
	m := New(buttonHeld)
	var actions []Action
	for _, e := range events {
		if a := e.apply(m, start.Add(e.after)); a != NoAction {
			actions = append(actions, a)
		}
	}
	return result{state: m.State(), name: m.Selected().Name, actions: actions}, m
}

func equal(a, b result) bool {
	return a.state == b.state && a.name == b.name && slices.Equal(a.actions, b.actions)
}

func TestMachine(t *testing.T) {
	t.Parallel()

	ms := time.Millisecond
	reached := PlayReached | LightOn
	stopped := StopHeating | LightOff
	nurukan := 40 * temperature.Degree
	tests := []struct {
		name       string
		buttonHeld bool
		events     []event
		want       result
	}{
		{name: "initial", events: nil, want: result{state: Selecting, name: "HINATAKAN"}},
		// 選択
		{
			name:   "forward selects hotter",
			events: rotateTimes(quadrature.Forward, 2),
			want:   result{state: Selecting, name: "NURUKAN"},
		},
		{
			name:   "forward then backward",
			events: slices.Concat(rotateTimes(quadrature.Forward, 3), rotateTimes(quadrature.Backward, 1)),
			want:   result{state: Selecting, name: "NURUKAN"},
		},
		{
			name:   "stops at the first",
			events: rotateTimes(quadrature.Backward, 2),
			want:   result{state: Selecting, name: "HINATAKAN"},
		},
		{
			name:   "stops at the last",
			events: rotateTimes(quadrature.Forward, 10),
			want:   result{state: Selecting, name: "TOBIKIRI"},
		},
		{
			name:   "backward from the last",
			events: slices.Concat(rotateTimes(quadrature.Forward, 10), rotateTimes(quadrature.Backward, 1)),
			want:   result{state: Selecting, name: "ATSUKAN"},
		},
		{name: "none step does not move", events: []event{rotate(quadrature.None)}, want: result{name: "HINATAKAN"}},
		// 決定
		{
			name:   "press starts heating",
			events: slices.Concat(rotateTimes(quadrature.Forward, 2), []event{press(0)}),
			want:   result{state: Heating, name: "NURUKAN", actions: []Action{StartHeating}},
		},
		{
			name:   "rotation while heating is ignored",
			events: slices.Concat([]event{press(0)}, rotateTimes(quadrature.Forward, 2)),
			want:   result{state: Heating, name: "HINATAKAN", actions: []Action{StartHeating}},
		},
		// 起動時の押しっぱなし
		{
			name:       "held at startup does not decide",
			buttonHeld: true,
			events:     []event{press(20 * ms), tick(2000 * ms)},
			want:       result{state: Selecting, name: "HINATAKAN"},
		},
		{
			name:       "held at startup then released and pressed",
			buttonHeld: true,
			events:     []event{release(500 * ms), press(800 * ms)},
			want:       result{state: Heating, name: "HINATAKAN", actions: []Action{StartHeating}},
		},
		// 決定に使った押下を押し続けても中止しない
		{
			name:   "holding the deciding press does not abort",
			events: []event{press(0), tick(1500 * ms), release(3000 * ms)},
			want:   result{state: Heating, name: "HINATAKAN", actions: []Action{StartHeating}},
		},
		// 長押しで中止
		{
			name:   "long press aborts heating",
			events: []event{press(0), release(100 * ms), press(200 * ms), tick(1199 * ms), tick(1200 * ms)},
			want:   result{state: Selecting, name: "HINATAKAN", actions: []Action{StartHeating, stopped}},
		},
		{
			name:   "just under the long press",
			events: []event{press(0), release(100 * ms), press(200 * ms), tick(1199 * ms), release(1199 * ms)},
			want:   result{state: Heating, name: "HINATAKAN", actions: []Action{StartHeating}},
		},
		// Tick が来なくても、離したときに押していた時間で中止する
		{
			name:   "long press detected on release",
			events: []event{press(0), release(100 * ms), press(200 * ms), release(1500 * ms)},
			want:   result{state: Selecting, name: "HINATAKAN", actions: []Action{StartHeating, stopped}},
		},
		{
			name:   "short press while heating is ignored",
			events: []event{press(0), release(100 * ms), press(200 * ms), release(300 * ms), tick(2000 * ms)},
			want:   result{state: Heating, name: "HINATAKAN", actions: []Action{StartHeating}},
		},
		{
			name: "long press aborts holding",
			events: []event{
				press(0), release(100 * ms), sake(5000*ms, 30*temperature.Degree),
				press(6000 * ms), tick(7000 * ms),
			},
			want: result{state: Selecting, name: "HINATAKAN", actions: []Action{StartHeating, reached, stopped}},
		},
		// 中止に使った押下を離して押し直すまで決定しない
		{
			name: "abort press is not reused to decide",
			events: []event{
				press(0), release(100 * ms), press(200 * ms), tick(1200 * ms), tick(3000 * ms), release(3000 * ms),
			},
			want: result{state: Selecting, name: "HINATAKAN", actions: []Action{StartHeating, stopped}},
		},
		{
			name: "abort keeps the selection and allows deciding again",
			events: slices.Concat(rotateTimes(quadrature.Forward, 2), []event{
				press(0), release(100 * ms), press(200 * ms), tick(1200 * ms), release(1300 * ms),
				rotate(quadrature.Forward), press(2000 * ms),
			}),
			want: result{
				state: Heating, name: "JOKAN", actions: []Action{StartHeating, stopped, StartHeating},
			},
		},
		{
			name:   "release exactly at the long press aborts",
			events: []event{press(0), release(100 * ms), press(200 * ms), release(1200 * ms)},
			want:   result{state: Selecting, name: "HINATAKAN", actions: []Action{StartHeating, stopped}},
		},
		// 時刻が押し始めより前に戻っても中止しない
		{
			name:   "tick before the press started does not abort",
			events: []event{press(0), release(100 * ms), press(2000 * ms), tick(500 * ms)},
			want:   result{state: Heating, name: "HINATAKAN", actions: []Action{StartHeating}},
		},
		// 加熱中に押し始め、押したまま到達しても長押しは数え続ける
		{
			name: "long press started while heating aborts after reaching",
			events: []event{
				press(0), release(100 * ms), press(200 * ms), tick(500 * ms),
				sake(700*ms, 30*temperature.Degree), tick(1000 * ms), tick(1200 * ms),
			},
			want: result{state: Selecting, name: "HINATAKAN", actions: []Action{StartHeating, reached, stopped}},
		},
		{
			name: "rotation while holding is ignored",
			events: slices.Concat([]event{press(0), sake(1000*ms, 30*temperature.Degree)},
				rotateTimes(quadrature.Forward, 2)),
			want: result{state: Holding, name: "HINATAKAN", actions: []Action{StartHeating, reached}},
		},
		// 到達
		{
			name:   "below the target keeps heating",
			events: slices.Concat(rotateTimes(quadrature.Forward, 2), []event{press(0), sake(1000*ms, nurukan-1)}),
			want:   result{state: Heating, name: "NURUKAN", actions: []Action{StartHeating}},
		},
		{
			name:   "reaching exactly the target",
			events: slices.Concat(rotateTimes(quadrature.Forward, 2), []event{press(0), sake(1000*ms, nurukan)}),
			want:   result{state: Holding, name: "NURUKAN", actions: []Action{StartHeating, reached}},
		},
		{
			name: "reached action only once",
			events: slices.Concat(rotateTimes(quadrature.Forward, 2), []event{
				press(0), sake(1000*ms, nurukan), sake(2000*ms, nurukan+temperature.Degree),
				sake(3000*ms, nurukan-temperature.Degree), sake(4000*ms, nurukan),
			}),
			want: result{state: Holding, name: "NURUKAN", actions: []Action{StartHeating, reached}},
		},
		{
			name:   "no reading never reaches",
			events: []event{press(0), tick(10 * time.Minute)},
			want:   result{state: Heating, name: "HINATAKAN", actions: []Action{StartHeating}},
		},
		{
			name:   "reading while selecting is ignored",
			events: []event{sake(0, 60*temperature.Degree)},
			want:   result{state: Selecting, name: "HINATAKAN"},
		},
		{
			name: "reaches again after abort and restart",
			events: []event{
				press(0), release(100 * ms), sake(1000*ms, 30*temperature.Degree),
				press(2000 * ms), tick(3000 * ms), release(3100 * ms),
				press(4000 * ms), sake(5000*ms, 30*temperature.Degree),
			},
			want: result{
				state: Holding, name: "HINATAKAN", actions: []Action{StartHeating, reached, stopped, StartHeating, reached},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got, _ := run(tt.buttonHeld, tt.events); !equal(got, tt.want) {
				t.Errorf("result = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestMachineSelectedIndex(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		events []event
		want   int
	}{
		{name: "initial", want: 0},
		{name: "forward", events: rotateTimes(quadrature.Forward, 2), want: 2},
		{name: "stops at the last", events: rotateTimes(quadrature.Forward, 10), want: 5},
		{name: "stops at the first", events: rotateTimes(quadrature.Backward, 1), want: 0},
		{
			name:   "kept while heating",
			events: slices.Concat(rotateTimes(quadrature.Forward, 3), []event{press(0)}, rotateTimes(quadrature.Forward, 1)),
			want:   3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, m := run(false, tt.events)
			if got := m.SelectedIndex(); got != tt.want {
				t.Errorf("SelectedIndex() = %d, want %d", got, tt.want)
			}
			if got, want := m.Selected(), preset.All()[tt.want]; got != want {
				t.Errorf("Selected() = %+v, want preset.All()[%d] = %+v", got, tt.want, want)
			}
		})
	}
}

func TestMachineReachedAt(t *testing.T) {
	t.Parallel()

	ms := time.Millisecond
	target := 30 * temperature.Degree
	tests := []struct {
		name   string
		events []event
		want   time.Duration
		zero   bool
	}{
		{
			name:   "time of the first reading at the target",
			events: []event{press(0), sake(1000*ms, target-1), sake(2000*ms, target), sake(3000*ms, target)},
			want:   2000 * ms,
		},
		{name: "not reached", events: []event{press(0), sake(1000*ms, target-1)}, zero: true},
		{
			name: "cleared by abort",
			events: []event{
				press(0), release(100 * ms), sake(1000*ms, target), press(2000 * ms), tick(3000 * ms),
			},
			zero: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, m := run(false, tt.events)
			got := m.ReachedAt()
			if tt.zero {
				if !got.IsZero() {
					t.Errorf("ReachedAt() = %v, want zero", got)
				}
				return
			}
			if want := startTime().Add(tt.want); !got.Equal(want) {
				t.Errorf("ReachedAt() = %v, want %v", got, want)
			}
		})
	}
}

func TestMachineHeatingAt(t *testing.T) {
	t.Parallel()

	ms := time.Millisecond
	target := 30 * temperature.Degree
	tests := []struct {
		name   string
		events []event
		want   time.Duration
		zero   bool
	}{
		{name: "selecting", events: nil, zero: true},
		{name: "time of the press", events: []event{press(500 * ms), release(600 * ms)}, want: 500 * ms},
		{
			name:   "kept while holding",
			events: []event{press(500 * ms), release(600 * ms), sake(1000*ms, target)},
			want:   500 * ms,
		},
		{
			name: "restarted after abort",
			events: []event{
				press(0), release(100 * ms), press(2000 * ms), tick(3000 * ms), release(3100 * ms), press(4000 * ms),
			},
			want: 4000 * ms,
		},
		{
			name:   "cleared by abort",
			events: []event{press(0), release(100 * ms), press(2000 * ms), tick(3000 * ms)},
			zero:   true,
		},
		{
			name:   "cleared by stop",
			events: []event{press(0), release(100 * ms), stop(1000*ms, Fault{Reason: safety.NotRising}, false)},
			zero:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, m := run(false, tt.events)
			got := m.HeatingAt()
			if tt.zero {
				if !got.IsZero() {
					t.Errorf("HeatingAt() = %v, want zero", got)
				}
				return
			}
			if want := startTime().Add(tt.want); !got.Equal(want) {
				t.Errorf("HeatingAt() = %v, want %v", got, want)
			}
		})
	}
}

func TestActionHas(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		action Action
		want   Action
		has    bool
	}{
		{name: "single", action: StartHeating, want: StartHeating, has: true},
		{name: "one of combined", action: PlayReached | LightOn, want: LightOn, has: true},
		{name: "all of combined", action: PlayReached | LightOn, want: PlayReached | LightOn, has: true},
		{name: "missing", action: PlayReached | LightOn, want: StopHeating, has: false},
		{name: "partly missing", action: LightOn, want: PlayReached | LightOn, has: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.action.Has(tt.want); got != tt.has {
				t.Errorf("Action(%d).Has(%d) = %t, want %t", tt.action, tt.want, got, tt.has)
			}
		})
	}
}

func TestStateString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		state State
		want  string
	}{
		{state: Selecting, want: "selecting"},
		{state: Heating, want: "heating"},
		{state: Holding, want: "holding"},
		{state: Stopped, want: "stopped"},
		{state: State(-1), want: "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			if got := tt.state.String(); got != tt.want {
				t.Errorf("State(%d).String() = %q, want %q", int(tt.state), got, tt.want)
			}
		})
	}
}

func TestMachineStop(t *testing.T) {
	t.Parallel()

	ms := time.Millisecond
	reached := PlayReached | LightOn
	stopped := StopHeating | LightOff
	alarm := StopHeating | LightOff | PlayAlarm
	hot := Fault{Reason: safety.WaterTooHot}
	tests := []struct {
		name       string
		buttonHeld bool
		events     []event
		want       result
		wantFault  Fault
	}{
		{
			name:      "stop while heating",
			events:    []event{press(0), release(100 * ms), stop(1000*ms, hot, false)},
			want:      result{state: Stopped, name: "HINATAKAN", actions: []Action{StartHeating, alarm}},
			wantFault: hot,
		},
		{
			name: "stop while holding",
			events: []event{
				press(0), release(100 * ms), sake(1000*ms, 30*temperature.Degree),
				stop(2000*ms, Fault{Reason: safety.HoldingTimeout}, false),
			},
			want:      result{state: Stopped, name: "HINATAKAN", actions: []Action{StartHeating, reached, alarm}},
			wantFault: Fault{Reason: safety.HoldingTimeout},
		},
		// 起動時にウォッチドッグのリセットを知らせる
		{
			name:      "stop while selecting",
			events:    []event{stop(0, Fault{Watchdog: true}, false)},
			want:      result{state: Stopped, name: "HINATAKAN", actions: []Action{alarm}},
			wantFault: Fault{Watchdog: true},
		},
		{
			name: "second stop keeps the first fault",
			events: []event{
				press(0), release(100 * ms), stop(1000*ms, hot, false),
				stop(2000*ms, Fault{Reason: safety.WaterSensorFault}, false),
			},
			want:      result{state: Stopped, name: "HINATAKAN", actions: []Action{StartHeating, alarm}},
			wantFault: hot,
		},
		// 確かめる
		{
			name:   "press clears the fault",
			events: []event{press(0), release(100 * ms), stop(1000*ms, hot, false), press(2000 * ms)},
			want:   result{state: Selecting, name: "HINATAKAN", actions: []Action{StartHeating, alarm, ClearFault}},
		},
		{
			name: "the clearing press does not start heating",
			events: []event{
				press(0), release(100 * ms), stop(1000*ms, hot, false),
				press(2000 * ms), tick(4000 * ms), release(4000 * ms),
			},
			want: result{state: Selecting, name: "HINATAKAN", actions: []Action{StartHeating, alarm, ClearFault}},
		},
		{
			name: "can start again after clearing",
			events: []event{
				press(0), release(100 * ms), stop(1000*ms, hot, false),
				press(2000 * ms), release(2100 * ms), press(3000 * ms),
			},
			want: result{
				state: Heating, name: "HINATAKAN", actions: []Action{StartHeating, alarm, ClearFault, StartHeating},
			},
		},
		{
			name:      "stays stopped without a press",
			events:    []event{press(0), release(100 * ms), stop(1000*ms, hot, false), tick(time.Hour)},
			want:      result{state: Stopped, name: "HINATAKAN", actions: []Action{StartHeating, alarm}},
			wantFault: hot,
		},
		// 止まったときに押していた押下は、離して押し直すまで確かめたとみなさない
		{
			name: "press held when stopped does not clear",
			events: []event{
				press(0), release(100 * ms), press(500 * ms), stop(1000*ms, hot, true), tick(3000 * ms),
			},
			want:      result{state: Stopped, name: "HINATAKAN", actions: []Action{StartHeating, alarm}},
			wantFault: hot,
		},
		{
			name: "release and press after a held stop clears",
			events: []event{
				press(0), release(100 * ms), press(500 * ms), stop(1000*ms, hot, true),
				release(1200 * ms), press(2000 * ms),
			},
			want: result{state: Selecting, name: "HINATAKAN", actions: []Action{StartHeating, alarm, ClearFault}},
		},
		// 長押しを数えている途中で止まっても、離したときに中止や延長は起きない
		{
			name: "release after a stop during a long press",
			events: []event{
				press(0), release(100 * ms), sake(500*ms, 30*temperature.Degree), press(600 * ms),
				stop(1000*ms, hot, true), release(1700 * ms),
			},
			want:      result{state: Stopped, name: "HINATAKAN", actions: []Action{StartHeating, reached, alarm}},
			wantFault: hot,
		},
		// 起動時の押しっぱなしのまま止まっても、離すまで確かめたとみなさない
		{
			name:       "held at startup then stopped",
			buttonHeld: true,
			events:     []event{stop(0, Fault{Watchdog: true}, true), press(100 * ms)},
			want:       result{state: Stopped, name: "HINATAKAN", actions: []Action{alarm}},
			wantFault:  Fault{Watchdog: true},
		},
		{
			name:      "rotation while stopped is ignored",
			events:    slices.Concat([]event{stop(0, hot, false)}, rotateTimes(quadrature.Forward, 2)),
			want:      result{state: Stopped, name: "HINATAKAN", actions: []Action{alarm}},
			wantFault: hot,
		},
		{
			name: "reading while stopped does not reach",
			events: []event{
				press(0), release(100 * ms), stop(1000*ms, hot, false), sake(2000*ms, 60*temperature.Degree),
			},
			want:      result{state: Stopped, name: "HINATAKAN", actions: []Action{StartHeating, alarm}},
			wantFault: hot,
		},
		{
			name: "abort is unaffected",
			events: []event{
				press(0), release(100 * ms), press(200 * ms), tick(1200 * ms),
			},
			want: result{state: Selecting, name: "HINATAKAN", actions: []Action{StartHeating, stopped}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, m := run(tt.buttonHeld, tt.events)
			if !equal(got, tt.want) {
				t.Errorf("result = %+v, want %+v", got, tt.want)
			}
			if got := m.Fault(); got != tt.wantFault {
				t.Errorf("Fault() = %+v, want %+v", got, tt.wantFault)
			}
		})
	}
}

func TestMachineUpdateHolding(t *testing.T) {
	t.Parallel()

	ms := time.Millisecond
	reached := PlayReached | LightOn
	holding := []event{press(0), release(100 * ms), sake(1000*ms, 30*temperature.Degree)}
	tests := []struct {
		name   string
		events []event
		want   []Action
	}{
		{
			name:   "warns once",
			events: slices.Concat(holding, []event{holdingWarning(true), holdingWarning(true)}),
			want:   []Action{StartHeating, reached, PlayWarning},
		},
		{
			name: "warns again after extension clears the warning",
			events: slices.Concat(holding, []event{
				holdingWarning(true), holdingWarning(false), holdingWarning(true),
			}),
			want: []Action{StartHeating, reached, PlayWarning, PlayWarning},
		},
		{
			name:   "no warning",
			events: slices.Concat(holding, []event{holdingWarning(false)}),
			want:   []Action{StartHeating, reached},
		},
		{
			name:   "ignored while heating",
			events: []event{press(0), holdingWarning(true)},
			want:   []Action{StartHeating},
		},
		{
			name: "warns again after restart",
			events: slices.Concat(holding, []event{
				holdingWarning(true), press(2000 * ms), tick(3000 * ms), release(3100 * ms),
				press(4000 * ms), sake(5000*ms, 30*temperature.Degree), holdingWarning(true),
			}),
			want: []Action{
				StartHeating, reached, PlayWarning, StopHeating | LightOff, StartHeating, reached, PlayWarning,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got, _ := run(false, tt.events); !slices.Equal(got.actions, tt.want) {
				t.Errorf("actions = %v, want %v", got.actions, tt.want)
			}
		})
	}
}

func TestMachineWarmWater(t *testing.T) {
	t.Parallel()

	ms := time.Millisecond
	// HINATAKAN（30℃）を選ぶ
	target := 30 * temperature.Degree
	// limit これより熱ければ知らせる
	limit := bath.WarmWaterLimit(target)
	tests := []struct {
		name   string
		events []event
		want   bool
	}{
		{name: "selecting", events: []event{water(0, limit+1)}, want: false},
		{name: "water above the limit at start", events: []event{press(0), water(1000*ms, limit+1)}, want: true},
		{name: "water at the limit at start", events: []event{press(0), water(1000*ms, limit)}, want: false},
		// 保温で落ち着く水温（境の 1℃ 下）くらいの湯は知らせない
		{
			name:   "slightly warm water at start",
			events: []event{press(0), water(1000*ms, limit-temperature.Degree)},
			want:   false,
		},
		{
			name:   "cleared when water falls to the limit",
			events: []event{press(0), water(1000*ms, limit+1), water(2000*ms, limit)},
			want:   false,
		},
		{
			name:   "stays while water is above the limit",
			events: []event{press(0), water(1000*ms, limit+1), water(2000*ms, limit+1)},
			want:   true,
		},
		// 加熱が進んで水温が境を超えても、始めたときに超えていなければ知らせない
		{
			name:   "water rising above the limit later",
			events: []event{press(0), water(1000*ms, target-1), water(2000*ms, limit+temperature.Degree)},
			want:   false,
		},
		{
			name:   "not shown while holding",
			events: []event{press(0), water(1000*ms, limit+1), sake(2000*ms, target)},
			want:   false,
		},
		{
			name: "checked again on restart",
			events: []event{
				press(0), release(100 * ms), water(1000*ms, limit+1),
				press(2000 * ms), tick(3000 * ms), release(3100 * ms),
				press(4000 * ms), water(5000*ms, target-1),
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, m := run(false, tt.events); m.WarmWater() != tt.want {
				t.Errorf("WarmWater() = %t, want %t", m.WarmWater(), tt.want)
			}
		})
	}
}

// TestMachineWarmWaterEachPreset プリセットごとに、知らせる境が bath.WarmWaterLimit になっているか確かめる
//
// 保温のあと同じプリセットで加熱し直したときの水温がこの境以下に収まることは、bath のシミュレーションで確かめている
func TestMachineWarmWaterEachPreset(t *testing.T) {
	t.Parallel()

	ms := time.Millisecond
	for i, ps := range preset.All() {
		limit := bath.WarmWaterLimit(ps.Target)
		tests := []struct {
			name  string
			water temperature.MilliCelsius
			want  bool
		}{
			{name: "at the limit", water: limit, want: false},
			{name: "above the limit", water: limit + 1, want: true},
		}
		for _, tt := range tests {
			t.Run(ps.Name+"/"+tt.name, func(t *testing.T) {
				t.Parallel()

				events := append(rotateTimes(quadrature.Forward, i), press(0), water(1000*ms, tt.water))
				if _, m := run(false, events); m.WarmWater() != tt.want {
					t.Errorf("WarmWater() at water %v = %t, want %t", tt.water, m.WarmWater(), tt.want)
				}
			})
		}
	}
}

func TestStatePhase(t *testing.T) {
	t.Parallel()

	tests := []struct {
		state State
		want  safety.Phase
	}{
		{state: Selecting, want: safety.Idle},
		{state: Heating, want: safety.Heating},
		{state: Holding, want: safety.Holding},
		{state: Stopped, want: safety.Idle},
		{state: State(-1), want: safety.Idle},
	}
	for _, tt := range tests {
		t.Run(tt.state.String(), func(t *testing.T) {
			t.Parallel()

			if got := tt.state.Phase(); got != tt.want {
				t.Errorf("State(%d).Phase() = %d, want %d", int(tt.state), got, tt.want)
			}
		})
	}
}

func TestMachineExtendHolding(t *testing.T) {
	t.Parallel()

	ms := time.Millisecond
	reached := PlayReached | LightOn
	tests := []struct {
		name   string
		events []event
		want   result
	}{
		// 保温中の短押しで延長を頼む
		{
			name: "short press while holding extends",
			events: []event{
				press(0), release(100 * ms), sake(5000*ms, 30*temperature.Degree),
				press(6000 * ms), release(6100 * ms), tick(8000 * ms),
			},
			want: result{state: Holding, name: "HINATAKAN", actions: []Action{StartHeating, reached, ExtendHolding}},
		},
		{
			name: "just under the long press while holding extends",
			events: []event{
				press(0), release(100 * ms), sake(5000*ms, 30*temperature.Degree),
				press(6000 * ms), tick(6999 * ms), release(6999 * ms),
			},
			want: result{state: Holding, name: "HINATAKAN", actions: []Action{StartHeating, reached, ExtendHolding}},
		},
		// 加熱中に押し始め、押している間に保温へ移っても、LongPress まで押し続ければ中止する
		{
			name: "press started while heating aborts after reaching",
			events: []event{
				press(0), release(100 * ms), press(500 * ms), sake(700*ms, 30*temperature.Degree), tick(1500 * ms),
			},
			want: result{state: Selecting, name: "HINATAKAN", actions: []Action{StartHeating, reached, StopHeating | LightOff}},
		},
		// 加熱中に押し始め、押している間に保温へ移って短く離しても延長しない
		{
			name: "press started while heating does not extend after reaching",
			events: []event{
				press(0), release(100 * ms), press(500 * ms), sake(700*ms, 30*temperature.Degree), release(900 * ms),
			},
			want: result{state: Holding, name: "HINATAKAN", actions: []Action{StartHeating, reached}},
		},
		{
			name: "next press while holding extends",
			events: []event{
				press(0), release(100 * ms), press(500 * ms), sake(700*ms, 30*temperature.Degree), release(900 * ms),
				press(1500 * ms), release(1600 * ms),
			},
			want: result{state: Holding, name: "HINATAKAN", actions: []Action{StartHeating, reached, ExtendHolding}},
		},
		// 決定に使った押下を保温に入ってから離しても延長しない（受け付けた押下ではないため）
		{
			name: "releasing the deciding press after reaching does not extend",
			events: []event{
				press(0), sake(500*ms, 30*temperature.Degree), release(800 * ms),
			},
			want: result{state: Holding, name: "HINATAKAN", actions: []Action{StartHeating, reached}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got, _ := run(false, tt.events); !equal(got, tt.want) {
				t.Errorf("result = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// rotateOneByOne RotateBy を入れる前に cmd/kandogo で行っていたのと同じく、steps の向きに Rotate を |steps| 回呼ぶ
func rotateOneByOne(m *Machine, steps int) {
	step := quadrature.Forward
	if steps < 0 {
		step = quadrature.Backward
		steps = -steps
	}
	for range steps {
		m.Rotate(step)
	}
}

func TestMachineRotateBy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		events []event
		steps  int
		want   int
	}{
		{name: "zero", steps: 0, want: 0},
		{name: "forward one", steps: 1, want: 1},
		{name: "forward many", steps: 3, want: 3},
		{name: "stops at the last", steps: 10, want: 5},
		{name: "stops at the first", steps: -1, want: 0},
		{name: "backward", events: rotateTimes(quadrature.Forward, 4), steps: -2, want: 2},
		{name: "backward past the first", events: rotateTimes(quadrature.Forward, 2), steps: -10, want: 0},
		{name: "forward from the last", events: rotateTimes(quadrature.Forward, 5), steps: 1, want: 5},
		{
			name:   "ignored while heating",
			events: slices.Concat(rotateTimes(quadrature.Forward, 2), []event{press(0)}),
			steps:  2,
			want:   2,
		},
		{
			name:   "ignored while stopped",
			events: slices.Concat(rotateTimes(quadrature.Forward, 1), []event{stop(0, Fault{Watchdog: true}, false)}),
			steps:  -1,
			want:   1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, got := run(false, tt.events)
			got.RotateBy(tt.steps)
			if got.SelectedIndex() != tt.want {
				t.Errorf("RotateBy(%d): SelectedIndex() = %d, want %d", tt.steps, got.SelectedIndex(), tt.want)
			}
			_, want := run(false, tt.events)
			rotateOneByOne(want, tt.steps)
			if got.SelectedIndex() != want.SelectedIndex() || got.State() != want.State() {
				t.Errorf("RotateBy(%d) = (%d, %v), Rotate one by one = (%d, %v)",
					tt.steps, got.SelectedIndex(), got.State(), want.SelectedIndex(), want.State())
			}
		})
	}
}

func TestMachinePresets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		events []event
	}{
		{name: "initial"},
		{name: "after rotating", events: rotateTimes(quadrature.Forward, 3)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, m := run(false, tt.events)
			if got := m.Presets(); !slices.Equal(got, preset.All()) {
				t.Errorf("Presets() = %+v, want preset.All() = %+v", got, preset.All())
			}
			if got, want := m.Presets()[m.SelectedIndex()], m.Selected(); got != want {
				t.Errorf("Presets()[SelectedIndex()] = %+v, want Selected() = %+v", got, want)
			}
		})
	}
}

// reactOneByOne React を入れる前に cmd/kandogo の react で行っていたのと同じ順に、Machine の各メソッドを呼ぶ
func reactOneByOne(m *Machine, st safety.Status, measured, buttonHeld bool, now time.Time) (Action, bool) {
	var action Action
	stopped := false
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

func TestMachineReact(t *testing.T) {
	t.Parallel()

	ms := time.Millisecond
	// HINATAKAN（30℃）を選ぶ
	target := 30 * temperature.Degree
	warm := bath.WarmWaterLimit(target) + 1
	cool := 20 * temperature.Degree
	alarm := StopHeating | LightOff | PlayAlarm
	reached := PlayReached | LightOn
	heating := []event{press(0), release(100 * ms)}
	holding := []event{press(0), release(100 * ms), sake(200*ms, target)}
	hot := safety.Status{Reason: safety.WaterTooHot}
	tests := []struct {
		name       string
		events     []event
		st         safety.Status
		measured   bool
		buttonHeld bool
		want       Action
		wantStop   bool
		wantState  State
		wantFault  Fault
		wantWarm   bool
	}{
		{name: "nothing while selecting", want: NoAction, wantState: Selecting},
		{name: "nothing while heating", events: heating, want: NoAction, wantState: Heating},
		// 止める
		{
			name:      "stop while heating",
			events:    heating,
			st:        hot,
			want:      alarm,
			wantStop:  true,
			wantState: Stopped,
			wantFault: Fault{Reason: safety.WaterTooHot},
		},
		{
			name:      "stop while selecting",
			st:        safety.Status{Reason: safety.WaterSensorFault},
			want:      alarm,
			wantStop:  true,
			wantState: Stopped,
			wantFault: Fault{Reason: safety.WaterSensorFault},
		},
		// すでに止めていれば、止めたとはみなさない（記録は 1 回だけ）
		{
			name:      "already stopped",
			events:    slices.Concat(heating, []event{stop(time.Second, Fault{Reason: safety.WaterTooHot}, false)}),
			st:        safety.Status{Reason: safety.WaterTooHot},
			want:      NoAction,
			wantStop:  false,
			wantState: Stopped,
			wantFault: Fault{Reason: safety.WaterTooHot},
		},
		// 押している途中で止めても、離すまで確かめたとはみなさない
		{
			name:       "stop with the button held",
			events:     heating,
			st:         hot,
			buttonHeld: true,
			want:       alarm,
			wantStop:   true,
			wantState:  Stopped,
			wantFault:  Fault{Reason: safety.WaterTooHot},
		},
		// 測り終えた回だけ酒温で到達する
		{
			name:      "reached when measured",
			events:    heating,
			st:        safety.Status{Sake: safety.Reading{Temp: target, Valid: true}},
			measured:  true,
			want:      reached,
			wantState: Holding,
		},
		{
			name:      "not reached when not measured",
			events:    heating,
			st:        safety.Status{Sake: safety.Reading{Temp: target, Valid: true}},
			want:      NoAction,
			wantState: Heating,
		},
		{
			name:      "not reached with an invalid sake",
			events:    heating,
			st:        safety.Status{Sake: safety.Reading{Temp: target}},
			measured:  true,
			want:      NoAction,
			wantState: Heating,
		},
		// 測り終えた回だけ水温を渡す
		{
			name:      "warm water when measured",
			events:    heating,
			st:        safety.Status{Water: safety.Reading{Temp: warm, Valid: true}},
			measured:  true,
			want:      NoAction,
			wantState: Heating,
			wantWarm:  true,
		},
		{
			name:      "water ignored when not measured",
			events:    heating,
			st:        safety.Status{Water: safety.Reading{Temp: warm, Valid: true}},
			want:      NoAction,
			wantState: Heating,
		},
		{
			name:      "water ignored when invalid",
			events:    heating,
			st:        safety.Status{Water: safety.Reading{Temp: warm}},
			measured:  true,
			want:      NoAction,
			wantState: Heating,
		},
		{
			name:      "cool water",
			events:    heating,
			st:        safety.Status{Water: safety.Reading{Temp: cool, Valid: true}},
			measured:  true,
			want:      NoAction,
			wantState: Heating,
		},
		// 保温の警告は測り終えていなくても毎回渡す
		{
			name:      "holding warning",
			events:    holding,
			st:        safety.Status{HoldingWarning: true},
			want:      PlayWarning,
			wantState: Holding,
		},
		{
			name:      "holding warning only once",
			events:    slices.Concat(holding, []event{holdingWarning(true)}),
			st:        safety.Status{HoldingWarning: true},
			want:      NoAction,
			wantState: Holding,
		},
		// 止めたあとに届いた酒温では到達せず、保温の警告も鳴らさない
		{
			name:   "stop wins over reaching",
			events: heating,
			st: safety.Status{
				Reason:         safety.SakeSensorFault,
				Sake:           safety.Reading{Temp: target, Valid: true},
				HoldingWarning: true,
			},
			measured:  true,
			want:      alarm,
			wantStop:  true,
			wantState: Stopped,
			wantFault: Fault{Reason: safety.SakeSensorFault},
		},
		{
			name:   "stop while holding",
			events: holding,
			st: safety.Status{
				Reason:         safety.HoldingTimeout,
				HoldingWarning: true,
			},
			want:      alarm,
			wantStop:  true,
			wantState: Stopped,
			wantFault: Fault{Reason: safety.HoldingTimeout},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			now := startTime().Add(time.Second)
			_, m := run(false, tt.events)
			got, gotStop := m.React(tt.st, tt.measured, tt.buttonHeld, now)
			if got != tt.want || gotStop != tt.wantStop {
				t.Errorf("React() = (%v, %t), want (%v, %t)", got, gotStop, tt.want, tt.wantStop)
			}
			if m.State() != tt.wantState {
				t.Errorf("State() = %v, want %v", m.State(), tt.wantState)
			}
			if m.Fault() != tt.wantFault {
				t.Errorf("Fault() = %+v, want %+v", m.Fault(), tt.wantFault)
			}
			if m.WarmWater() != tt.wantWarm {
				t.Errorf("WarmWater() = %t, want %t", m.WarmWater(), tt.wantWarm)
			}

			_, ref := run(false, tt.events)
			want, wantStop := reactOneByOne(ref, tt.st, tt.measured, tt.buttonHeld, now)
			if got != want || gotStop != wantStop || !reflect.DeepEqual(m, ref) {
				t.Errorf("React() = (%v, %t, %+v), calling one by one = (%v, %t, %+v)", got, gotStop, *m, want, wantStop, *ref)
			}
		})
	}
}
