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

// TestAlarmIsLongestTone 異常の音は 1 回だけ、ほかのどの音よりも長く鳴らして聞き分けられるようにする
func TestAlarmIsLongestTone(t *testing.T) {
	t.Parallel()

	alarm := Alarm()
	if len(alarm) != 1 {
		t.Fatalf("Alarm() has %d tones, want 1", len(alarm))
	}
	for _, p := range allPatterns() {
		if p.name == "alarm" {
			continue
		}
		for _, tone := range p.make() {
			if tone.On >= alarm[0].On {
				t.Errorf("%s tone %v is not shorter than alarm %v", p.name, tone.On, alarm[0].On)
			}
		}
	}
}

// TestReachedRepeatsClick 到達音は操作音と同じ短い音を、操作音より多く鳴らす
func TestReachedRepeatsClick(t *testing.T) {
	t.Parallel()

	click, reached := Click(), Reached()
	if len(reached) <= len(click) {
		t.Errorf("Reached() has %d tones, want more than Click() %d", len(reached), len(click))
	}
	for i, tone := range reached {
		if tone.On != click[0].On {
			t.Errorf("Reached()[%d].On = %v, want %v as Click()", i, tone.On, click[0].On)
		}
	}
}
