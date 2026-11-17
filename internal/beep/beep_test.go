package beep

import (
	"slices"
	"testing"
	"time"
)

func TestRepeat(t *testing.T) {
	t.Parallel()

	tone := Tone{On: 100 * time.Millisecond, Off: 50 * time.Millisecond}
	tests := []struct {
		name  string
		count int
		want  Pattern
	}{
		{name: "negative", count: -1, want: nil},
		{name: "zero", count: 0, want: nil},
		{name: "once", count: 1, want: Pattern{tone}},
		{name: "three times", count: 3, want: Pattern{tone, tone, tone}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := Repeat(tone, tt.count); !slices.Equal(got, tt.want) {
				t.Errorf("Repeat(%v, %d) = %v, want %v", tone, tt.count, got, tt.want)
			}
		})
	}
}

// event Play が出力に対して行ったことの記録
type event struct {
	kind  string
	sleep time.Duration
}

// recorder Start / Stop と sleep の呼び出しを順に記録する Sounder
type recorder struct {
	events []event
}

func (r *recorder) Start() { r.events = append(r.events, event{kind: "start"}) }

func (r *recorder) Stop() { r.events = append(r.events, event{kind: "stop"}) }

func (r *recorder) sleep(d time.Duration) {
	r.events = append(r.events, event{kind: "sleep", sleep: d})
}

func TestPlay(t *testing.T) {
	t.Parallel()

	short := Tone{On: 100 * time.Millisecond, Off: 50 * time.Millisecond}
	long := Tone{On: time.Second}
	tests := []struct {
		name    string
		pattern Pattern
		want    []event
	}{
		{name: "empty", pattern: nil, want: nil},
		{
			name:    "single",
			pattern: Pattern{long},
			want: []event{
				{kind: "start"}, {kind: "sleep", sleep: time.Second},
				{kind: "stop"}, {kind: "sleep", sleep: 0},
			},
		},
		{
			name:    "in order",
			pattern: Pattern{short, long},
			want: []event{
				{kind: "start"}, {kind: "sleep", sleep: 100 * time.Millisecond},
				{kind: "stop"}, {kind: "sleep", sleep: 50 * time.Millisecond},
				{kind: "start"}, {kind: "sleep", sleep: time.Second},
				{kind: "stop"}, {kind: "sleep", sleep: 0},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var r recorder
			Play(tt.pattern, &r, r.sleep)
			if !slices.Equal(r.events, tt.want) {
				t.Errorf("Play(%v) events = %v, want %v", tt.pattern, r.events, tt.want)
			}
		})
	}
}
