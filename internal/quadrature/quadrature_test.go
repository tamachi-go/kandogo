package quadrature

import (
	"slices"
	"strconv"
	"testing"
)

// テストで並べやすいよう、A・B の順に h（High）/ l（Low）で書いた別名
const (
	ll = PhaseALowBLow
	hl = PhaseAHighBLow
	hh = PhaseAHighBHigh
	lh = PhaseALowBHigh
)

// run start から始めて samples を順に Update に渡し、None 以外のステップを集める
func run(detent, start Phase, samples []Phase) []Step {
	d := NewDecoder(detent, start)
	var steps []Step
	for _, s := range samples {
		if step := d.Update(s); step != None {
			steps = append(steps, step)
		}
	}
	return steps
}

func TestDecoderUpdate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		detent  Phase
		start   Phase
		samples []Phase
		want    []Step
	}{
		{name: "no change", detent: hh, start: hh, samples: []Phase{hh, hh, hh}, want: nil},
		{name: "forward one step", detent: hh, start: hh, samples: []Phase{lh, ll, hl, hh}, want: []Step{Forward}},
		{name: "backward one step", detent: hh, start: hh, samples: []Phase{hl, ll, lh, hh}, want: []Step{Backward}},
		{name: "not yet at the detent", detent: hh, start: hh, samples: []Phase{lh, ll, hl}, want: nil},
		{
			name:    "forward two steps",
			detent:  hh,
			start:   hh,
			samples: []Phase{lh, ll, hl, hh, lh, ll, hl, hh},
			want:    []Step{Forward, Forward},
		},
		// 向きを変えた直後の 1 クリックも落とさない
		{
			name:    "forward then backward",
			detent:  hh,
			start:   hh,
			samples: []Phase{lh, ll, hl, hh, hl, ll, lh, hh},
			want:    []Step{Forward, Backward},
		},
		{
			name:    "backward then forward",
			detent:  hh,
			start:   hh,
			samples: []Phase{hl, ll, lh, hh, lh, ll, hl, hh},
			want:    []Step{Backward, Forward},
		},
		{
			name:    "chatter at the detent is not a step",
			detent:  hh,
			start:   hh,
			samples: []Phase{lh, hh, lh, hh, hl, hh},
			want:    nil,
		},
		{
			name:    "chatter midway cancels out",
			detent:  hh,
			start:   hh,
			samples: []Phase{lh, ll, lh, ll, hl, ll, hl, hh},
			want:    []Step{Forward},
		},
		{
			name:    "reverse halfway returns to the detent",
			detent:  hh,
			start:   hh,
			samples: []Phase{lh, ll, lh, hh},
			want:    nil,
		},
		{
			name:    "reverse halfway then backward one step",
			detent:  hh,
			start:   hh,
			samples: []Phase{lh, ll, lh, hh, hl, ll, lh, hh},
			want:    []Step{Backward},
		},
		// hh→ll で飛んだ 2 遷移は数えないが、残りの 2 遷移でステップになる
		{
			name:    "invalid transition still counts the click",
			detent:  hh,
			start:   hh,
			samples: []Phase{ll, hl, hh},
			want:    []Step{Forward},
		},
		{
			name:    "invalid transition does not shift later steps",
			detent:  hh,
			start:   hh,
			samples: []Phase{ll, hl, hh, lh, ll, hl, hh, hl, ll, lh, hh},
			want:    []Step{Forward, Forward, Backward},
		},
		{
			name:    "invalid transitions back and forth are not a step",
			detent:  hh,
			start:   hh,
			samples: []Phase{ll, hh, ll, hh},
			want:    nil,
		},
		// 半クリック位置で起動したら、最初に入ったデテントを基準にする
		{
			name:    "start halfway then forward and backward",
			detent:  hh,
			start:   ll,
			samples: []Phase{hl, hh, lh, ll, hl, hh, hl, ll, lh, hh},
			want:    []Step{Forward, Forward, Backward},
		},
		{
			name:    "start halfway then backward",
			detent:  hh,
			start:   ll,
			samples: []Phase{lh, hh, hl, ll, lh, hh},
			want:    []Step{Backward, Backward},
		},
		{
			name:    "start next to the detent snaps to it",
			detent:  hh,
			start:   hl,
			samples: []Phase{hh, lh, ll, hl, hh, hl, ll, lh, hh},
			want:    []Step{Forward, Backward},
		},
		{
			name:    "detent with both low",
			detent:  ll,
			start:   ll,
			samples: []Phase{hl, hh, lh, ll, lh, hh, hl, ll, lh, hh, hl, ll},
			want:    []Step{Forward, Backward, Backward},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := run(tt.detent, tt.start, tt.samples); !slices.Equal(got, tt.want) {
				t.Errorf("steps = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDecoderSwapABReverses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		samples []Phase
		want    Step
	}{
		{name: "forward becomes backward", samples: []Phase{lh, ll, hl, hh}, want: Backward},
		{name: "backward becomes forward", samples: []Phase{hl, ll, lh, hh}, want: Forward},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// A と B を入れ替えて配線したときの読み取り値
			swapped := make([]Phase, 0, len(tt.samples))
			for _, s := range tt.samples {
				a, b := s == hl || s == hh, s == lh || s == hh
				swapped = append(swapped, PhaseOf(b, a))
			}
			if got := run(hh, hh, swapped); !slices.Equal(got, []Step{tt.want}) {
				t.Errorf("steps = %v, want [%v]", got, tt.want)
			}
		})
	}
}

func TestPhaseOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		a, b bool
		want Phase
	}{
		{a: false, b: false, want: ll},
		{a: true, b: false, want: hl},
		{a: true, b: true, want: hh},
		{a: false, b: true, want: lh},
	}
	for _, tt := range tests {
		t.Run(tt.want.String(), func(t *testing.T) {
			t.Parallel()

			if got := PhaseOf(tt.a, tt.b); got != tt.want {
				t.Errorf("PhaseOf(%t, %t) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestStepString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		step Step
		want string
	}{
		{step: Forward, want: "forward"},
		{step: Backward, want: "backward"},
		{step: None, want: "none"},
		{step: Step(2), want: "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			if got := tt.step.String(); got != tt.want {
				t.Errorf("Step(%d).String() = %q, want %q", int(tt.step), got, tt.want)
			}
		})
	}
}

func TestPhaseString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		phase Phase
		want  string
	}{
		{phase: ll, want: "ll"},
		{phase: hl, want: "hl"},
		{phase: hh, want: "hh"},
		{phase: lh, want: "lh"},
		{phase: Phase(phaseCount), want: "unknown"},
		{phase: Phase(99), want: "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.phase.String()+"/"+strconv.Itoa(int(tt.phase)), func(t *testing.T) {
			t.Parallel()

			if got := tt.phase.String(); got != tt.want {
				t.Errorf("Phase(%d).String() = %q, want %q", int(tt.phase), got, tt.want)
			}
		})
	}
}
