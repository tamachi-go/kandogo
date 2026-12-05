package preset

import (
	"slices"
	"testing"

	"github.com/tamachi-go/kandogo/internal/temperature"
)

func TestAll(t *testing.T) {
	t.Parallel()

	// docs/control.md の「燗のプリセット」と同じ並び・値
	want := []Preset{
		{Name: "HINATAKAN", Target: 30 * temperature.Degree},
		{Name: "HITOHADA", Target: 35 * temperature.Degree},
		{Name: "NURUKAN", Target: 40 * temperature.Degree},
		{Name: "JOKAN", Target: 45 * temperature.Degree},
		{Name: "ATSUKAN", Target: 50 * temperature.Degree},
		{Name: "TOBIKIRI", Target: 55 * temperature.Degree},
	}
	if got := All(); !slices.Equal(got, want) {
		t.Errorf("All() = %v, want %v", got, want)
	}
}

func TestAllReturnsFreshSlice(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		index int
	}{
		{name: "first", index: 0},
		{name: "last", index: len(All()) - 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			modified := All()
			modified[tt.index].Target = 0
			if got := All()[tt.index].Target; got == 0 {
				t.Errorf("All()[%d].Target = %v after modifying an earlier result, want unchanged", tt.index, got)
			}
		})
	}
}
