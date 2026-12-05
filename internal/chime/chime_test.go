package chime

import (
	"slices"
	"testing"

	"github.com/tamachi-go/kandogo/internal/beep"
)

// namedPattern 鳴らし分ける音の名前と作り方
type namedPattern struct {
	name string
	make func() beep.Pattern
}

func allPatterns() []namedPattern {
	return []namedPattern{
		{name: "click", make: Click},
		{name: "reached", make: Reached},
		{name: "alarm", make: Alarm},
		{name: "warning", make: Warning},
	}
}

// TestPatternsAreDistinct 知らせる内容ごとに違う音にする
func TestPatternsAreDistinct(t *testing.T) {
	t.Parallel()

	patterns := allPatterns()
	for i, a := range patterns {
		for _, b := range patterns[i+1:] {
			t.Run(a.name+" vs "+b.name, func(t *testing.T) {
				t.Parallel()

				if slices.Equal(a.make(), b.make()) {
					t.Errorf("%s and %s are the same pattern %v", a.name, b.name, a.make())
				}
			})
		}
	}
}

func TestReturnsNewPattern(t *testing.T) {
	t.Parallel()

	for _, p := range allPatterns() {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()

			first := p.make()
			want := slices.Clone(first)
			first[0].On = 0
			if got := p.make(); !slices.Equal(got, want) {
				t.Errorf("after changing the first result, %s() = %v, want %v", p.name, got, want)
			}
		})
	}
}
