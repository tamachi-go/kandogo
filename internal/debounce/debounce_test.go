package debounce

import (
	"slices"
	"testing"
	"time"
)

const settle = 20 * time.Millisecond

// sample 起動からの経過時間 after に読んだ入力 raw
type sample struct {
	after time.Duration
	raw   bool
}

// startTime テストで使う起動時刻を返す（グローバル変数を避けるため関数にしている）
func startTime() time.Time {
	return time.Date(2026, time.November, 18, 0, 0, 0, 0, time.UTC)
}

// observed 起動からの経過時間で表した Change
type observed struct {
	active bool
	after  time.Duration
}

// run initial から始めて samples を順に Update に渡し、確定した変化を集める
func run(initial bool, samples []sample) []observed {
	start := startTime()
	f := New(settle, initial, start)
	var changes []observed
	for _, s := range samples {
		if c, ok := f.Update(start.Add(s.after), s.raw); ok {
			changes = append(changes, observed{active: c.Active, after: c.Since.Sub(start)})
		}
	}
	return changes
}

// hold from から to まで 1ms ごとに raw を読んだ samples を返す（to を含む）
func hold(from, to time.Duration, raw bool) []sample {
	var samples []sample
	for after := from; after <= to; after += time.Millisecond {
		samples = append(samples, sample{after: after, raw: raw})
	}
	return samples
}

func TestFilterUpdate(t *testing.T) {
	t.Parallel()

	ms := time.Millisecond
	tests := []struct {
		name    string
		initial bool
		samples []sample
		want    []observed
	}{
		{name: "no input", initial: false, samples: hold(0, 100*ms, false), want: nil},
		{
			name:    "settled exactly at the settle time",
			initial: false,
			samples: []sample{{after: 10 * ms, raw: true}, {after: 30 * ms, raw: true}},
			want:    []observed{{active: true, after: 10 * ms}},
		},
		{
			name:    "just before the settle time",
			initial: false,
			samples: []sample{{after: 10 * ms, raw: true}, {after: 29 * ms, raw: true}},
			want:    nil,
		},
		{
			name:    "short chatter is ignored",
			initial: false,
			samples: slices.Concat(
				hold(0, 5*ms, true), hold(6*ms, 10*ms, false), hold(11*ms, 15*ms, true), hold(16*ms, 100*ms, false),
			),
			want: nil,
		},
		// 押し始めの跳ね返りが収まった時点から数える
		{
			name:    "chatter then press",
			initial: false,
			samples: slices.Concat(hold(0, 3*ms, true), hold(4*ms, 5*ms, false), hold(6*ms, 40*ms, true)),
			want:    []observed{{active: true, after: 6 * ms}},
		},
		{
			name:    "held down reports once",
			initial: false,
			samples: hold(0, 2000*ms, true),
			want:    []observed{{active: true, after: 0}},
		},
		{
			name:    "press and release",
			initial: false,
			samples: slices.Concat(hold(0, 1000*ms, true), hold(1001*ms, 1100*ms, false)),
			want:    []observed{{active: true, after: 0}, {active: false, after: 1001 * ms}},
		},
		// 離した瞬間に接点が跳ね返っても、押したままとは数えない
		{
			name:    "bounce on release",
			initial: false,
			samples: slices.Concat(
				hold(0, 100*ms, true),
				hold(101*ms, 102*ms, false), hold(103*ms, 104*ms, true), hold(105*ms, 200*ms, false),
			),
			want: []observed{{active: true, after: 0}, {active: false, after: 105 * ms}},
		},
		{
			name:    "initially active then released",
			initial: true,
			samples: slices.Concat(hold(0, 50*ms, true), hold(51*ms, 100*ms, false)),
			want:    []observed{{active: false, after: 51 * ms}},
		},
		// ポーリングが遅れて間が空いても、変化した時刻は最初に読めた時刻になる
		{
			name:    "sparse samples",
			initial: false,
			samples: []sample{
				{after: 0, raw: true}, {after: 500 * ms, raw: true},
				{after: 900 * ms, raw: false}, {after: 1000 * ms, raw: false},
			},
			want: []observed{{active: true, after: 0}, {active: false, after: 900 * ms}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := run(tt.initial, tt.samples); !slices.Equal(got, tt.want) {
				t.Errorf("changes = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFilterActive(t *testing.T) {
	t.Parallel()

	ms := time.Millisecond
	tests := []struct {
		name    string
		initial bool
		samples []sample
		want    bool
	}{
		{name: "initial inactive", initial: false, samples: nil, want: false},
		{name: "initial active", initial: true, samples: nil, want: true},
		{name: "not settled yet", initial: false, samples: hold(0, 19*ms, true), want: false},
		{name: "settled", initial: false, samples: hold(0, 20*ms, true), want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			start := startTime()
			f := New(settle, tt.initial, start)
			for _, s := range tt.samples {
				f.Update(start.Add(s.after), s.raw)
			}
			if got := f.Active(); got != tt.want {
				t.Errorf("Active() = %t, want %t", got, tt.want)
			}
		})
	}
}
