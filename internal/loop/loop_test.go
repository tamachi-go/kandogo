package loop

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tamachi-go/kandogo/internal/debounce"
	"github.com/tamachi-go/kandogo/internal/eta"
	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/screen"
	"github.com/tamachi-go/kandogo/internal/telemetry"
	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/thermometer"
	"github.com/tamachi-go/kandogo/internal/ui"
)

const (
	// testHeaterPeriod cmd/kandogo と同じ時間比例の周期
	testHeaterPeriod = 2 * time.Second
	// coldWater / coldSake 加熱を始めるときの水温と酒温（目標の HINATAKAN 30℃ から遠く、ヒーターを全開にする）
	coldWater = 20 * temperature.Degree
	coldSake  = 20 * temperature.Degree
	// hotWater 目標（HINATAKAN 30℃）の水温の目標より熱い湯（bath は出力を止める）
	hotWater = 60 * temperature.Degree
	// warmSake 目標（HINATAKAN 30℃）に届いた酒温
	warmSake = 30 * temperature.Degree
	// sakeStep 値の跳び（safety の 5℃）とみなされずに酒温を上げる幅
	sakeStep = 4 * temperature.Degree
	// holdingLimit safety の延長しないときの保温の上限
	holdingLimit = 2 * time.Hour
	// beyondStallWindow safety が「上がらない」を確かめる期間（ほぼ全開で 10 分）を過ぎた時刻
	beyondStallWindow = 11 * time.Minute
	// stallAt 冷えたまま加熱を続け、safety が水温が上がらないとして止める時刻
	stallAt = 91 * time.Minute
)

// rig 機器の interface をすべて満たし、Runner が呼んだ順と引数を calls に記録する
//
// 入力（ボタン・プローブ・画面の Due）は tick で 1 周ごとに決める
type rig struct {
	calls    []string
	steps    int
	change   debounce.Change
	changed  bool
	held     bool
	measured bool
	water    thermometer.Result
	sake     thermometer.Result
	due      bool
}

func (r *rig) Set(on bool) { r.logf("gate.Set(%v)", on) }

func (r *rig) Take() int {
	r.logf("encoder.Take")
	steps := r.steps
	r.steps = 0
	return steps
}

func (r *rig) Update(time.Time) (debounce.Change, bool) {
	r.logf("button.Update")
	changed := r.changed
	r.changed = false
	return r.change, changed
}

func (r *rig) Active() bool {
	r.logf("button.Active")
	return r.held
}

func (r *rig) Poll(time.Time) bool {
	r.logf("probes.Poll")
	return r.measured
}

func (r *rig) Water() thermometer.Result {
	r.logf("probes.Water")
	return r.water
}

func (r *rig) Sake() thermometer.Result {
	r.logf("probes.Sake")
	return r.sake
}

func (r *rig) Report() { r.logf("probes.Report") }

func (r *rig) Due(time.Time) bool {
	r.logf("display.Due")
	return r.due
}

func (r *rig) Show(_ time.Time, lines screen.Lines) {
	r.logf("display.Show(%s)", strings.TrimSpace(lines[0]))
}

func (r *rig) Event(msg string) { r.logf("log.Event(%s)", msg) }

func (r *rig) Stopped(reason safety.Reason) { r.logf("log.Stopped(%v)", reason) }

func (r *rig) Record(rec telemetry.Record) {
	r.logf("log.Record(%v on=%v stop=%v)", rec.State, rec.On, rec.Stop)
}

func (r *rig) Alarm()   { r.logf("sounds.Alarm") }
func (r *rig) Reached() { r.logf("sounds.Reached") }
func (r *rig) Warning() { r.logf("sounds.Warning") }
func (r *rig) Click()   { r.logf("sounds.Click") }
func (r *rig) On()      { r.logf("light.On") }
func (r *rig) Off()     { r.logf("light.Off") }

func (r *rig) logf(format string, args ...any) {
	r.calls = append(r.calls, fmt.Sprintf(format, args...))
}

// button tick でのボタンの変化
type button int

const (
	untouched button = iota
	press
	release
)

// tick メインループ 1 周分の入力
type tick struct {
	// at 起動からの時刻
	at     time.Duration
	button button
	// rotate エンコーダーを回したクリック数
	rotate int
	// measured 測り終えた回か（false なら water・sake・waterErr・sakeErr は見ない）
	measured bool
	water    temperature.MilliCelsius
	sake     temperature.MilliCelsius
	waterErr bool
	sakeErr  bool
	// due 画面を組み立て直す回か
	due bool
}

// errRead 読めなかったプローブの結果
var errRead = errors.New("read failed")

func testStart() time.Time {
	return time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC)
}

// newRunner 機器をすべて r にした Runner を返す
func newRunner(t *testing.T, r *rig) *Runner[*rig, *rig, *rig] {
	t.Helper()
	runner, err := New(Devices[*rig, *rig, *rig]{
		Gate:    r,
		Sounds:  r,
		Light:   r,
		Encoder: r,
		Button:  r,
		Probes:  r,
		Display: r,
		Log:     r,
	}, testHeaterPeriod, testStart())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	r.calls = nil
	return runner
}

// feed tk を r の入力にする
func (r *rig) feed(tk tick, now time.Time) {
	r.steps = tk.rotate
	r.due = tk.due
	r.measured = tk.measured
	switch tk.button {
	case press:
		r.held = true
		r.change, r.changed = debounce.Change{Active: true, Since: now}, true
	case release:
		r.held = false
		r.change, r.changed = debounce.Change{Active: false, Since: now}, true
	case untouched:
	}
	if !tk.measured {
		return
	}
	r.water = thermometer.Result{Temp: tk.water}
	if tk.waterErr {
		r.water = thermometer.Result{Err: errRead}
	}
	r.sake = thermometer.Result{Temp: tk.sake}
	if tk.sakeErr {
		r.sake = thermometer.Result{Err: errRead}
	}
}

// run ticks を順に Step に渡し、1 周ごとに呼ばれたものを返す
func run(t *testing.T, ticks []tick) [][]string {
	t.Helper()
	var r rig
	runner := newRunner(t, &r)
	traces := make([][]string, 0, len(ticks))
	for _, tk := range ticks {
		now := testStart().Add(tk.at)
		r.feed(tk, now)
		runner.Step(now)
		traces = append(traces, r.calls)
		r.calls = nil
	}
	return traces
}

// gateOf 1 周の記録から、ゲートに出した値を返す
func gateOf(t *testing.T, calls []string) bool {
	t.Helper()
	for _, c := range calls {
		switch c {
		case "gate.Set(true)":
			return true
		case "gate.Set(false)":
			return false
		}
	}
	t.Fatalf("gate.Set was not called: %v", calls)
	return false
}

// startTicks 冷えた状態で加熱を始めて（押して離して）1 秒たつまで
func startTicks() []tick {
	return []tick{
		{at: 0, button: press, measured: true, water: coldWater, sake: coldSake},
		{at: time.Second, button: release, measured: true, water: coldWater, sake: coldSake},
	}
}

// reachTicks startTicks のあと、酒温を跳びとみなされない幅で上げて目標に届き、保温に移るまで（届いたのは最後の tick）
func reachTicks() []tick {
	ticks := startTicks()
	sake := coldSake
	at := 2 * time.Second
	for sake < warmSake {
		sake = min(sake+sakeStep, warmSake)
		ticks = append(ticks, tick{at: at, measured: true, water: coldWater, sake: sake})
		at += time.Second
	}
	return ticks
}

func lastAt(ticks []tick) time.Duration {
	return ticks[len(ticks)-1].at
}

// stoppedTicks startTicks のあと、水温が上がらないまま加熱を続けて safety が止めるまで（止めたのは最後の tick）
func stoppedTicks() []tick {
	return append(startTicks(), tick{at: stallAt, measured: true, water: coldWater, sake: coldSake})
}

// TestStepGate 止めたループ・一時的に読めないループですぐゲートを OFF にし、加熱を始めたループで ON にする（driver に同じループの status を渡す）
func TestStepGate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		ticks []tick
		// want 1 周ごとにゲートへ出す値
		want []bool
		// stopsAt safety が止めて log.Stopped が出る周の番号（なければ nil）
		stopsAt []int
	}{
		{
			// 前のループ（選択中）の判定を渡すと、始めたループだけ OFF になる
			name:  "on in the loop that starts heating",
			ticks: startTicks(),
			want:  []bool{true, true},
		},
		{
			// 止めた直後の 1 周でも ON に残らない
			name: "off in the loop that safety stops",
			ticks: append(stoppedTicks(),
				tick{at: stallAt + time.Second, measured: true, water: coldWater, sake: coldSake}),
			want:    []bool{true, true, false, false},
			stopsAt: []int{2},
		},
		{
			// 理由を付けずに ON を許さなかったループ（1 回読めなかった）も同じループで OFF にする
			name: "off in the loop that the water probe fails once",
			ticks: append(startTicks(),
				tick{at: 2 * time.Second, measured: true, waterErr: true, sake: coldSake},
				tick{at: 3 * time.Second, measured: true, water: coldWater, sake: coldSake}),
			want: []bool{true, true, false, true},
		},
		{
			name: "off in the loop that the sake probe fails once",
			ticks: append(startTicks(),
				tick{at: 2 * time.Second, measured: true, water: coldWater, sakeErr: true},
				tick{at: 3 * time.Second, measured: true, water: coldWater, sake: coldSake}),
			want: []bool{true, true, false, true},
		},
		{
			// safety には前のループで実際に出した出力率を渡す（湯が水温の目標より熱く bath が出力を止めている間は「上がらない」で止めない）
			name: "keeps running while bath holds the output off",
			ticks: []tick{
				{at: 0, button: press, measured: true, water: hotWater, sake: coldSake},
				{at: time.Second, button: release, measured: true, water: hotWater, sake: coldSake},
				{at: beyondStallWindow, measured: true, water: hotWater, sake: coldSake},
			},
			want: []bool{false, false, false},
		},
		{
			name: "off in the loop that the user aborts",
			ticks: append(startTicks(),
				tick{at: 2 * time.Second, button: press},
				tick{at: 2*time.Second + ui.LongPress},
				tick{at: 3*time.Second + ui.LongPress, button: release}),
			want: []bool{true, true, true, false, false},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			traces := run(t, tt.ticks)
			got := make([]bool, 0, len(traces))
			var stopsAt []int
			for i, calls := range traces {
				got = append(got, gateOf(t, calls))
				if slices.ContainsFunc(calls, isStopped) {
					stopsAt = append(stopsAt, i)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("gate = %v, want %v\ntraces: %v", got, tt.want, traces)
			}
			if !slices.Equal(stopsAt, tt.stopsAt) {
				t.Errorf("stopped at %v, want %v\ntraces: %v", stopsAt, tt.stopsAt, traces)
			}
		})
	}
}

// TestStepGateBeforeOutputs どのループでも、ゲートを出してから log・probes.Report・sounds・light・display.Show を呼ぶ
//
// cmd/kandogo では log・probes.Report と音を捨てたときの println がシリアルに、display.Show が I2C に書き、送信が空くまで戻らないものがある
// 先に呼ぶと、止めると決めたループでゲートが前の状態のまま残り得る
// light（PWM で待たない）も sounds と同じ notify でまとめて後ろに置くので、ここで見る
func TestStepGateBeforeOutputs(t *testing.T) {
	t.Parallel()

	stopped := stoppedTicks()
	after := lastAt(stopped)
	// 画面も組み立て直す回にする
	stoppedShown := slices.Clone(stopped)
	stoppedShown[len(stoppedShown)-1].due = true
	reach := reachTicks()
	limitAt := lastAt(reach) + holdingLimit
	holding := func(at time.Duration, b button) tick {
		return tick{at: at, button: b, measured: true, water: coldWater, sake: warmSake}
	}
	waterFails := func(at time.Duration) tick {
		return tick{at: at, measured: true, waterErr: true, sake: coldSake}
	}
	tests := []struct {
		name  string
		ticks []tick
		// want 最後の 1 周でゲートの後に呼ぶ出力
		want []string
	}{
		{
			name:  "stopped while heating",
			ticks: stoppedShown,
			want: []string{
				"probes.Report", "log.Stopped(not rising)", "log.Record(stopped on=false stop=not rising)",
				"sounds.Alarm", "light.Off", "display.Show(STOPPED)",
			},
		},
		{
			// 読めなかった理由と、それで止めた記録が同じループに出る
			name:  "stopped by the water probe",
			ticks: append(startTicks(), waterFails(2*time.Second), waterFails(3*time.Second), waterFails(4*time.Second)),
			want: []string{
				"probes.Report", "log.Stopped(water sensor fault)", "log.Record(stopped on=false stop=water sensor fault)",
				"sounds.Alarm", "light.Off",
			},
		},
		{
			name:  "holding timeout",
			ticks: append(slices.Clone(reach), holding(limitAt-ui.LongPress/2, untouched), holding(limitAt, untouched)),
			want: []string{
				"probes.Report", "log.Stopped(holding timeout)", "log.Record(stopped on=false stop=holding timeout)",
				"sounds.Alarm", "light.Off",
			},
		},
		{
			name:  "holding extended",
			ticks: append(slices.Clone(reach), holding(limitAt-ui.LongPress/2, press), holding(limitAt, release)),
			want: []string{
				"log.Event(holding extended)", "probes.Report", "log.Record(holding on=true stop=none)", "sounds.Click",
			},
		},
		{
			name: "fault cleared",
			ticks: append(slices.Clone(stopped),
				tick{at: after + time.Second, button: press, measured: true, water: coldWater, sake: coldSake}),
			want: []string{
				"log.Event(fault cleared)", "probes.Report", "log.Record(selecting on=false stop=none)", "sounds.Click",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			traces := run(t, tt.ticks)
			for i, calls := range traces {
				gate := slices.IndexFunc(calls, isGate)
				if gate < 0 {
					t.Fatalf("loop %d: gate.Set was not called: %v", i, calls)
				}
				if first := slices.IndexFunc(calls, isOutput); first >= 0 && first < gate {
					t.Errorf("loop %d: %q before gate.Set: %v", i, calls[first], calls)
				}
			}
			last := traces[len(traces)-1]
			got := slices.DeleteFunc(slices.Clone(last), func(c string) bool { return !isOutput(c) })
			if !slices.Equal(got, tt.want) {
				t.Errorf("outputs in the last loop = %v, want %v", got, tt.want)
			}
		})
	}
}

func isGate(c string) bool {
	return strings.HasPrefix(c, "gate.Set(")
}

// isOutput ゲートより後に呼ぶ出力（Step の doc の順番 4 に挙げたもの）
func isOutput(c string) bool {
	for _, prefix := range []string{"log.", "probes.Report", "sounds.", "light.", "display.Show("} {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

// TestStepClearFault 確かめたループでは Reset を Update より前に呼び、止めた理由が残らない
func TestStepClearFault(t *testing.T) {
	t.Parallel()

	stopped := stoppedTicks()
	after := lastAt(stopped)
	clearing := tick{at: after + time.Second, button: press, measured: true, water: coldWater, sake: coldSake}
	tests := []struct {
		name  string
		ticks []tick
		// want 最後の 1 周で呼ばれるもののうち、log・sounds・light・gate
		want []string
	}{
		{
			name:  "stopped",
			ticks: stopped,
			want: []string{
				"gate.Set(false)",
				"log.Stopped(not rising)",
				"log.Record(stopped on=false stop=not rising)",
				"sounds.Alarm",
				"light.Off",
			},
		},
		{
			// Reset が Update より後だと、前の理由でもう一度止めて異常音を鳴らす
			name:  "clear fault",
			ticks: append(slices.Clone(stopped), clearing),
			want: []string{
				"gate.Set(false)",
				"log.Event(fault cleared)",
				"log.Record(selecting on=false stop=none)",
				"sounds.Click",
			},
		},
		{
			name: "start again after clearing",
			ticks: append(slices.Clone(stopped), clearing,
				tick{at: after + 2*time.Second, button: release, measured: true, water: coldWater, sake: coldSake},
				tick{at: after + 3*time.Second, button: press, measured: true, water: coldWater, sake: coldSake}),
			want: []string{"gate.Set(true)", "log.Record(heating on=true stop=none)", "sounds.Click"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			traces := run(t, tt.ticks)
			if got := outputs(traces[len(traces)-1]); !slices.Equal(got, tt.want) {
				t.Errorf("last loop = %v, want %v", got, tt.want)
			}
		})
	}
}

// outputs calls から、入力を読む呼び出し（encoder・button・probes・display.Due）を除く
func outputs(calls []string) []string {
	return slices.DeleteFunc(slices.Clone(calls), func(c string) bool {
		for _, input := range []string{"encoder.", "button.", "probes.", "display.Due"} {
			if strings.HasPrefix(c, input) {
				return true
			}
		}
		return false
	})
}

// TestStepExtendHolding 延長できるかは前のループの判定で決まり、上限に届くループで延ばせばそのループで止めない
func TestStepExtendHolding(t *testing.T) {
	t.Parallel()

	reach := reachTicks()
	reachedAt := lastAt(reach)
	// 保温を数え始めるのは、届いたループの次のループの Update から
	limitAt := reachedAt + holdingLimit
	// 長押し（中止）にならないよう ui.LongPress より短く押す
	pressAt := limitAt - ui.LongPress/2
	holding := func(at time.Duration, b button) tick {
		return tick{at: at, button: b, measured: true, water: coldWater, sake: warmSake}
	}
	tests := []struct {
		name  string
		ticks []tick
		want  []string
	}{
		{
			name:  "times out without extending",
			ticks: append(slices.Clone(reach), holding(pressAt, untouched), holding(limitAt, untouched)),
			want: []string{
				"gate.Set(false)",
				"log.Stopped(holding timeout)",
				"log.Record(stopped on=false stop=holding timeout)",
				"sounds.Alarm",
				"light.Off",
			},
		},
		{
			// 前のループは保温中で止めていないので延ばせ、このループの Update は延ばした上限で判定する
			// 延長を Update の後に回すと、このループで止めてから延長を頼むことになり延ばせない
			name:  "extended in the loop that reaches the limit",
			ticks: append(slices.Clone(reach), holding(pressAt, press), holding(limitAt, release)),
			want: []string{
				"gate.Set(true)",
				"log.Event(holding extended)",
				"log.Record(holding on=true stop=none)",
				"sounds.Click",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			traces := run(t, tt.ticks)
			if got := outputs(traces[len(traces)-1]); !slices.Equal(got, tt.want) {
				t.Errorf("last loop = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestStepMeasuredOnly 測り終えた回だけ記録し、残り時間の見積もりに渡す
func TestStepMeasuredOnly(t *testing.T) {
	t.Parallel()

	measured := func(at time.Duration, sake temperature.MilliCelsius) tick {
		return tick{at: at, measured: true, water: coldWater, sake: sake}
	}
	// 見積もりは前に取り込んだ回から 30 秒たった回だけ取り込むので、測っていない回をその 30 秒以上あとに置く
	// 測る間隔は safety のセンサーのタイムアウト（5 秒）より短くし、途中で止めないようにする
	tests := []struct {
		name  string
		ticks []tick
		// estimated 見積もりに渡す tick の時刻（測り終えた加熱中の回）
		estimated []time.Duration
	}{
		{
			name: "heating",
			ticks: append(startTicks(),
				measured(29*time.Second, coldSake),
				tick{at: 31 * time.Second},
				measured(33*time.Second, coldSake+temperature.Degree),
				measured(60*time.Second, coldSake+temperature.Degree),
				tick{at: 64 * time.Second},
				measured(66*time.Second, coldSake+2*temperature.Degree)),
			estimated: []time.Duration{0, time.Second, 29 * time.Second, 33 * time.Second, 60 * time.Second, 66 * time.Second},
		},
		{
			name:  "selecting",
			ticks: []tick{measured(0, coldSake), {at: time.Second}, measured(2*time.Second, coldSake)},
		},
		{
			// 届いたループ（4 秒）は React で保温に移ってから見積もるかを決めるので渡さない
			name: "holding",
			ticks: append(reachTicks(),
				measured(30*time.Second, warmSake),
				tick{at: 34 * time.Second},
				measured(35*time.Second, warmSake)),
			estimated: []time.Duration{0, time.Second, 2 * time.Second, 3 * time.Second},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var r rig
			runner := newRunner(t, &r)
			// want estimated の回だけを渡した見積もり（目標は HINATAKAN の warmSake）
			var want eta.Estimator
			for _, tk := range tt.ticks {
				if slices.Contains(tt.estimated, tk.at) {
					want.Add(testStart().Add(tk.at), warmSake, tk.sake, tk.water)
				}
			}
			for i, tk := range tt.ticks {
				now := testStart().Add(tk.at)
				r.feed(tk, now)
				runner.Step(now)
				if got := slices.ContainsFunc(r.calls, isRecord); got != tk.measured {
					t.Errorf("tick %d (measured %v): recorded = %v, calls %v", i, tk.measured, got, r.calls)
				}
				// 途中で止めると見積もりに渡さなくなり、測り終えた回かどうかを確かめられない
				if slices.ContainsFunc(r.calls, isStopped) {
					t.Fatalf("tick %d: stopped: %v", i, r.calls)
				}
				r.calls = nil
			}
			if runner.estimator != want {
				t.Errorf("estimator = %+v, want %+v", runner.estimator, want)
			}
		})
	}
}

func isStopped(c string) bool {
	return strings.HasPrefix(c, "log.Stopped(")
}

func isRecord(c string) bool {
	return strings.HasPrefix(c, "log.Record(")
}

// TestStepOrder 機器を呼ぶ順番（cmd/kandogo の step から移したときと同じ）
func TestStepOrder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		ticks []tick
		want  []string
	}{
		{
			name:  "idle without measurement",
			ticks: []tick{{at: 0}},
			want: []string{
				"encoder.Take", "button.Update",
				"probes.Poll", "probes.Water", "probes.Sake",
				"button.Active",
				"gate.Set(false)",
				"display.Due",
			},
		},
		{
			name:  "start heating with display",
			ticks: []tick{{at: 0, rotate: 1, button: press, measured: true, water: coldWater, sake: coldSake, due: true}},
			want: []string{
				"encoder.Take", "button.Update",
				"probes.Poll", "probes.Water", "probes.Sake",
				"button.Active",
				"gate.Set(true)",
				"probes.Report",
				"probes.Water", "probes.Sake", "log.Record(heating on=true stop=none)",
				"sounds.Click",
				"display.Due", "display.Show(HEATING   00:00)",
			},
		},
		{
			name: "stopped by safety",
			ticks: append(stoppedTicks()[:2],
				tick{at: stallAt, measured: true, water: coldWater, sake: coldSake, due: true}),
			want: []string{
				"encoder.Take", "button.Update",
				"probes.Poll", "probes.Water", "probes.Sake",
				"button.Active",
				"gate.Set(false)",
				"probes.Report", "log.Stopped(not rising)",
				"probes.Water", "probes.Sake", "log.Record(stopped on=false stop=not rising)",
				"sounds.Alarm", "light.Off",
				"display.Due", "display.Show(STOPPED)",
			},
		},
		{
			name:  "clear fault",
			ticks: append(stoppedTicks(), tick{at: stallAt + time.Second, button: press}),
			want: []string{
				"encoder.Take", "button.Update",
				"probes.Poll", "probes.Water", "probes.Sake",
				"button.Active",
				"gate.Set(false)",
				"log.Event(fault cleared)",
				"sounds.Click",
				"display.Due",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			traces := run(t, tt.ticks)
			if got := traces[len(traces)-1]; !slices.Equal(got, tt.want) {
				t.Errorf("calls =\n%v\nwant\n%v", got, tt.want)
			}
		})
	}
}

// TestNotifyRestart ウォッチドッグのリセットを知らせたら停止の画面になり、確かめるまでゲートを ON にしない
func TestNotifyRestart(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want []string
	}{
		// ボタンを押したまま起動した場面は ui.New がすでに押下を受け付けない状態にしているので、ここでは区別できない（ui のテストで確かめている）
		{name: "released", want: []string{"button.Active", "sounds.Alarm", "light.Off"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var r rig
			runner := newRunner(t, &r)
			runner.NotifyRestart()
			if !slices.Equal(r.calls, tt.want) {
				t.Errorf("NotifyRestart() calls = %v, want %v", r.calls, tt.want)
			}
			if got := runner.panel.State(); got != ui.Stopped {
				t.Errorf("State() = %v, want %v", got, ui.Stopped)
			}
			now := testStart()
			r.feed(tick{measured: true, water: coldWater, sake: coldSake}, now)
			r.calls = nil
			runner.Step(now)
			if gateOf(t, r.calls) {
				t.Errorf("gate is on after NotifyRestart: %v", r.calls)
			}
		})
	}
}

func TestNewInvalidHeaterPeriod(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		period time.Duration
	}{
		{name: "zero", period: 0},
		{name: "negative", period: -testHeaterPeriod},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var r rig
			runner, err := New(Devices[*rig, *rig, *rig]{
				Gate: &r, Sounds: &r, Light: &r, Encoder: &r, Button: &r, Probes: &r, Display: &r, Log: &r,
			}, tt.period, testStart())
			if err == nil || runner != nil {
				t.Errorf("New(period %v) returned runner %t, error %v, want no runner and an error",
					tt.period, runner != nil, err)
			}
		})
	}
}
