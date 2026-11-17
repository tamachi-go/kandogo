package temperature

import (
	"math"
	"testing"
)

func TestMilliCelsiusString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   MilliCelsius
		want string
	}{
		{name: "zero", in: 0, want: "0.000"},
		{name: "positive", in: 25062, want: "25.062"},
		{name: "leading zeros in fraction", in: 85005, want: "85.005"},
		{name: "whole degree", in: 125 * Degree, want: "125.000"},
		{name: "negative", in: -10125, want: "-10.125"},
		{name: "negative below one degree", in: -62, want: "-0.062"},
		{name: "min int32", in: math.MinInt32, want: "-2147483.648"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.in.String(); got != tt.want {
				t.Errorf("MilliCelsius(%d).String() = %q, want %q", int32(tt.in), got, tt.want)
			}
		})
	}
}
