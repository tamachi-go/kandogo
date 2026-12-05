package screen

import (
	"testing"
	"time"

	"github.com/tamachi-go/kandogo/internal/preset"
	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/ui"
)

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
			view: View{State: ui.Selecting, Presets: preset.All(), Selected: 0, Sake: sake, Water: water},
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
			view: View{State: ui.Selecting, Presets: preset.All(), Selected: 2, Sake: sake, Water: water},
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
			view: View{State: ui.Selecting, Presets: preset.All(), Selected: 5, Sake: sake, Water: water},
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
			view: View{State: ui.Selecting, Presets: preset.All()[:2], Selected: 1, Sake: sake, Water: water},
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
			view: View{State: ui.Selecting, Presets: preset.All(), Selected: 0},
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
			name: "holding",
			view: View{
				State:    ui.Holding,
				Presets:  preset.All(),
				Selected: 4,
				Sake:     Reading{Temp: 50 * temperature.Degree, Valid: true},
				Water:    Reading{Temp: -1250, Valid: true},
				Elapsed:  5*time.Minute + 7*time.Second + 900*time.Millisecond,
				// 延長しきったあと（CanExtend が false）
				HoldingLeft: 54*time.Minute + 53*time.Second,
			},
			want: Lines{
				"KEEP      05:07",
				"ATSUKAN   50C",
				"SAKE  50.0C",
				"WATER -1.3C",
				"LEFT  54:53",
				"HOLD BTN TO STOP",
			},
		},
		{
			// 到達したループ（safety がまだ保温の判定をしていない）は残り時間を出さない
			name: "warm water, heating left and zero left are not shown while holding",
			view: View{
				State:            ui.Holding,
				Presets:          preset.All(),
				Selected:         0,
				Sake:             sake,
				Water:            water,
				HeatingLeft:      5 * time.Minute,
				HeatingLeftKnown: true,
				WarmWater:        true,
			},
			want: Lines{
				"KEEP      00:00",
				"HINATAKAN 30C",
				"SAKE  32.5C",
				"WATER 45.1C",
				"",
				"HOLD BTN TO STOP",
			},
		},
		{
			name: "holding can extend",
			view: View{
				State:       ui.Holding,
				Presets:     preset.All(),
				Selected:    2,
				Sake:        sake,
				Water:       water,
				Elapsed:     time.Minute,
				HoldingLeft: 119 * time.Minute,
				CanExtend:   true,
			},
			want: Lines{
				"KEEP      01:00",
				"NURUKAN   40C",
				"SAKE  32.5C",
				"WATER 45.1C",
				"LEFT  119:00",
				"TAP:MORE HOLD:STOP",
			},
		},
		{
			name: "holding warning",
			view: View{
				State:          ui.Holding,
				Presets:        preset.All(),
				Selected:       2,
				Sake:           sake,
				Water:          water,
				Elapsed:        115 * time.Minute,
				HoldingLeft:    4*time.Minute + 59*time.Second,
				HoldingWarning: true,
				CanExtend:      true,
			},
			want: Lines{
				"KEEP      115:00",
				"NURUKAN   40C",
				"SAKE  32.5C",
				"WATER 45.1C",
				"LEFT  04:59 !",
				"TAP:MORE HOLD:STOP",
			},
		},
		{
			name: "stopped",
			view: View{
				State:    ui.Stopped,
				Presets:  preset.All(),
				Selected: 2,
				Water:    water,
				Fault:    ui.Fault{Reason: safety.SakeSensorFault},
			},
			want: Lines{
				"STOPPED",
				"SAKE SENSOR ERR",
				"CHECK SAKE PROBE",
				"SAKE  --.-C",
				"WATER 45.1C",
				"PRESS BTN TO OK",
			},
		},
		{
			name: "stopped by watchdog",
			view: View{State: ui.Stopped, Presets: preset.All(), Fault: ui.Fault{Watchdog: true}},
			want: Lines{
				"STOPPED",
				"WATCHDOG RESET",
				"HEATER WAS STOPPED",
				"SAKE  --.-C",
				"WATER --.-C",
				"PRESS BTN TO OK",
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

func TestRenderHeating(t *testing.T) {
	t.Parallel()

	sake := Reading{Temp: 32500, Valid: true}
	water := Reading{Temp: 45062, Valid: true}

	tests := []struct {
		name string
		view View
		want Lines
	}{
		{
			name: "heating",
			view: View{
				State:            ui.Heating,
				Presets:          preset.All(),
				Selected:         2,
				Sake:             sake,
				Water:            water,
				HeatingElapsed:   12*time.Minute + 34*time.Second + 900*time.Millisecond,
				HeatingLeft:      18 * time.Minute,
				HeatingLeftKnown: true,
			},
			want: Lines{
				"HEATING   12:34",
				"NURUKAN   40C",
				"SAKE  32.5C",
				"WATER 45.1C",
				"LEFT  ~18 MIN",
				"HOLD BTN TO STOP",
			},
		},
		{
			// 始めてすぐはまだ見積もれない
			name: "heating just started",
			view: View{State: ui.Heating, Presets: preset.All(), Selected: 2, Sake: sake, Water: water},
			want: Lines{
				"HEATING   00:00",
				"NURUKAN   40C",
				"SAKE  32.5C",
				"WATER 45.1C",
				"LEFT  --",
				"HOLD BTN TO STOP",
			},
		},
		{
			name: "heating with unreadable sake",
			view: View{
				State:          ui.Heating,
				Presets:        preset.All(),
				Selected:       2,
				Water:          water,
				HeatingElapsed: 100 * time.Minute,
				HeatingLeft:    time.Minute, HeatingLeftKnown: true,
			},
			want: Lines{
				"HEATING   100:00",
				"NURUKAN   40C",
				"SAKE  --.-C",
				"WATER 45.1C",
				"LEFT  ~1 MIN",
				"HOLD BTN TO STOP",
			},
		},
		{
			// 湯が熱すぎることを見込みより優先して知らせる
			name: "heating with warm water",
			view: View{
				State:            ui.Heating,
				Presets:          preset.All(),
				Selected:         0,
				Sake:             sake,
				Water:            water,
				HeatingElapsed:   time.Minute,
				HeatingLeft:      5 * time.Minute,
				HeatingLeftKnown: true,
				WarmWater:        true,
			},
			want: Lines{
				"HEATING   01:00",
				"HINATAKAN 30C",
				"SAKE  32.5C",
				"WATER 45.1C",
				"WATER TOO WARM",
				"HOLD BTN TO STOP",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := Render(tt.view); got != tt.want {
				t.Errorf("Render() =\n%q\nwant\n%q", got, tt.want)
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
		{name: "stopped", state: ui.Stopped},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for i, p := range preset.All() {
				for _, r := range readings {
					v := View{
						State:          tt.state,
						Presets:        preset.All(),
						Selected:       i,
						Sake:           r,
						Water:          r,
						Elapsed:        999 * time.Minute,
						HeatingElapsed: 999 * time.Minute,
						// eta は 99 分までしか出さないが、桁の多い値でも収まるか確かめる
						HeatingLeft:      999 * time.Minute,
						HeatingLeftKnown: true,
						HoldingLeft:      999 * time.Minute,
						HoldingWarning:   true,
						CanExtend:        true,
						WarmWater:        true,
						Fault:            ui.Fault{Reason: safety.WaterSensorFault},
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

func TestFaultText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		fault     ui.Fault
		wantCause string
	}{
		{name: "water sensor", fault: ui.Fault{Reason: safety.WaterSensorFault}, wantCause: "WATER SENSOR ERR"},
		{name: "sake sensor", fault: ui.Fault{Reason: safety.SakeSensorFault}, wantCause: "SAKE SENSOR ERR"},
		{name: "water too hot", fault: ui.Fault{Reason: safety.WaterTooHot}, wantCause: "WATER TOO HOT"},
		{name: "rising too fast", fault: ui.Fault{Reason: safety.RisingTooFast}, wantCause: "DRY HEAT?"},
		{name: "not rising", fault: ui.Fault{Reason: safety.NotRising}, wantCause: "NOT HEATING"},
		{name: "heating timeout", fault: ui.Fault{Reason: safety.HeatingTimeout}, wantCause: "TIMEOUT"},
		{name: "holding timeout", fault: ui.Fault{Reason: safety.HoldingTimeout}, wantCause: "HOLD TIMEOUT"},
		{name: "watchdog", fault: ui.Fault{Watchdog: true}, wantCause: "WATCHDOG RESET"},
		{name: "none", fault: ui.Fault{}, wantCause: "UNKNOWN ERROR"},
		{name: "unknown", fault: ui.Fault{Reason: safety.Reason(-1)}, wantCause: "UNKNOWN ERROR"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cause, hint := faultText(tt.fault)
			if cause != tt.wantCause {
				t.Errorf("faultText(%+v) cause = %q, want %q", tt.fault, cause, tt.wantCause)
			}
			for _, text := range []string{cause, hint} {
				if len(text) > Columns {
					t.Errorf("faultText(%+v) %q has %d chars, want at most %d", tt.fault, text, len(text), Columns)
				}
			}
		})
	}
}

func TestHeatingLeftLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		left  time.Duration
		known bool
		want  string
	}{
		{name: "unknown", left: 0, known: false, want: "LEFT  --"},
		{name: "unknown ignores left", left: 3 * time.Minute, known: false, want: "LEFT  --"},
		{name: "one minute", left: time.Minute, known: true, want: "LEFT  ~1 MIN"},
		{name: "longest", left: 99 * time.Minute, known: true, want: "LEFT  ~99 MIN"},
		{name: "three digits", left: 999 * time.Minute, known: true, want: "LEFT  ~999 MIN"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := heatingLeftLine(tt.left, tt.known)
			if got != tt.want {
				t.Errorf("heatingLeftLine(%v, %v) = %q, want %q", tt.left, tt.known, got, tt.want)
			}
			if len(got) > Columns {
				t.Errorf("heatingLeftLine(%v, %v) has %d chars, want at most %d", tt.left, tt.known, len(got), Columns)
			}
		})
	}
}
