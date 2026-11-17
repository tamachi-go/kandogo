package screen

import (
	"testing"
	"time"

	"github.com/tamachi-go/kandogo/internal/preset"
	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/ui"
)

// presetAt i 番目のプリセットを返す
func presetAt(i int) preset.Preset {
	return preset.All()[i]
}

func TestRender(t *testing.T) {
	t.Parallel()

	sake := Reading{Temp: 32500, Valid: true}
	water := Reading{Temp: 45062, Valid: true}

	tests := []struct {
		name string
		view View
		want Lines
	}{
		{
			name: "selecting first",
			view: View{State: ui.Selecting, Presets: preset.All(), Selected: presetAt(0), Sake: sake, Water: water},
			want: Lines{
				"> HINATAKAN 30C",
				"  HITOHADA  35C",
				"  NURUKAN   40C",
				"  JOKAN     45C",
				"SAKE  32.5C",
				"WATER 45.1C",
			},
		},
		{
			name: "selecting keeps one above cursor",
			view: View{State: ui.Selecting, Presets: preset.All(), Selected: presetAt(2), Sake: sake, Water: water},
			want: Lines{
				"  HITOHADA  35C",
				"> NURUKAN   40C",
				"  JOKAN     45C",
				"  ATSUKAN   50C",
				"SAKE  32.5C",
				"WATER 45.1C",
			},
		},
		{
			name: "selecting last stops scrolling at end",
			view: View{State: ui.Selecting, Presets: preset.All(), Selected: presetAt(5), Sake: sake, Water: water},
			want: Lines{
				"  NURUKAN   40C",
				"  JOKAN     45C",
				"  ATSUKAN   50C",
				"> TOBIKIRI  55C",
				"SAKE  32.5C",
				"WATER 45.1C",
			},
		},
		{
			name: "selecting fewer presets than rows",
			view: View{State: ui.Selecting, Presets: preset.All()[:2], Selected: presetAt(1), Sake: sake, Water: water},
			want: Lines{
				"  HINATAKAN 30C",
				"> HITOHADA  35C",
				"",
				"",
				"SAKE  32.5C",
				"WATER 45.1C",
			},
		},
		{
			name: "selecting without readings",
			view: View{State: ui.Selecting, Presets: preset.All(), Selected: presetAt(0)},
			want: Lines{
				"> HINATAKAN 30C",
				"  HITOHADA  35C",
				"  NURUKAN   40C",
				"  JOKAN     45C",
				"SAKE  --.-C",
				"WATER --.-C",
			},
		},
		{
			name: "heating",
			view: View{State: ui.Heating, Presets: preset.All(), Selected: presetAt(2), Sake: sake, Water: water},
			want: Lines{
				"HEATING",
				"NURUKAN   40C",
				"SAKE  32.5C",
				"WATER 45.1C",
				"",
				"HOLD BUTTON TO STOP",
			},
		},
		{
			name: "heating with unreadable sake",
			view: View{State: ui.Heating, Presets: preset.All(), Selected: presetAt(2), Water: water},
			want: Lines{
				"HEATING",
				"NURUKAN   40C",
				"SAKE  --.-C",
				"WATER 45.1C",
				"",
				"HOLD BUTTON TO STOP",
			},
		},
		{
			name: "holding",
			view: View{
				State:    ui.Holding,
				Presets:  preset.All(),
				Selected: presetAt(4),
				Sake:     Reading{Temp: 50 * temperature.Degree, Valid: true},
				Water:    Reading{Temp: -1250, Valid: true},
				Elapsed:  5*time.Minute + 7*time.Second + 900*time.Millisecond,
			},
			want: Lines{
				"KEEP      05:07",
				"ATSUKAN   50C",
				"SAKE  50.0C",
				"WATER -1.3C",
				"",
				"HOLD BUTTON TO STOP",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := Render(tt.view)
			if got != tt.want {
				t.Errorf("Render() =\n%q\nwant\n%q", got, tt.want)
			}
			for i, line := range got {
				if len(line) > Columns {
					t.Errorf("line %d %q has %d chars, want at most %d", i, line, len(line), Columns)
				}
			}
		})
	}
}

func TestRenderFitsColumns(t *testing.T) {
	t.Parallel()

	// 表示が最も長くなる値（3 桁の温度、負の温度、99 分超え）
	readings := []Reading{
		{Temp: 125 * temperature.Degree, Valid: true},
		{Temp: -55 * temperature.Degree, Valid: true},
		{},
	}
	tests := []struct {
		name  string
		state ui.State
	}{
		{name: "selecting", state: ui.Selecting},
		{name: "heating", state: ui.Heating},
		{name: "holding", state: ui.Holding},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for _, p := range preset.All() {
				for _, r := range readings {
					v := View{
						State:    tt.state,
						Presets:  preset.All(),
						Selected: p,
						Sake:     r,
						Water:    r,
						Elapsed:  999 * time.Minute,
					}
					for i, line := range Render(v) {
						if len(line) > Columns {
							t.Errorf("%s line %d %q has %d chars, want at most %d", p.Name, i, line, len(line), Columns)
						}
					}
				}
			}
		})
	}
}

func TestClock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   time.Duration
		want string
	}{
		{name: "zero", in: 0, want: "00:00"},
		{name: "truncates sub second", in: 59*time.Second + 999*time.Millisecond, want: "00:59"},
		{name: "one minute", in: time.Minute, want: "01:00"},
		{name: "over an hour", in: 75*time.Minute + 3*time.Second, want: "75:03"},
		{name: "over 99 minutes", in: 123*time.Minute + 45*time.Second, want: "123:45"},
		{name: "negative is zero", in: -time.Second, want: "00:00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := clock(tt.in); got != tt.want {
				t.Errorf("clock(%v) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
