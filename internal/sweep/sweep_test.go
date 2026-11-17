package sweep

import (
	"math"
	"testing"

	"github.com/tamachi-go/kandogo/internal/temperature"
)

func TestRangeAt(t *testing.T) {
	t.Parallel()

	const deg = temperature.Degree
	sake := Range{Low: 30 * deg, High: 55 * deg, Step: deg / 2}
	tests := []struct {
		name string
		r    Range
		tick int32
		want temperature.MilliCelsius
	}{
		{name: "start at low", r: sake, tick: 0, want: 30 * deg},
		{name: "rising", r: sake, tick: 1, want: 30*deg + deg/2},
		{name: "reaches high", r: sake, tick: 50, want: 55 * deg},
		{name: "falling", r: sake, tick: 51, want: 54*deg + deg/2},
		{name: "back to low", r: sake, tick: 100, want: 30 * deg},
		{name: "next period", r: sake, tick: 101, want: 30*deg + deg/2},
		{name: "negative tick", r: sake, tick: -1, want: 30*deg + deg/2},
		{name: "max tick", r: sake, tick: math.MaxInt32, want: 53*deg + deg/2},
		{
			name: "turns before exceeding high",
			r:    Range{Low: 0, High: 10 * deg, Step: 3 * deg},
			tick: 4,
			want: 6 * deg,
		},
		{name: "zero step", r: Range{Low: 30 * deg, High: 55 * deg}, tick: 7, want: 30 * deg},
		{name: "high below low", r: Range{Low: 55 * deg, High: 30 * deg, Step: deg}, tick: 7, want: 55 * deg},
		{name: "step wider than range", r: Range{Low: 30 * deg, High: 31 * deg, Step: 2 * deg}, tick: 7, want: 30 * deg},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.r.At(tt.tick); got != tt.want {
				t.Errorf("%+v.At(%d) = %v, want %v", tt.r, tt.tick, got, tt.want)
			}
		})
	}
}
