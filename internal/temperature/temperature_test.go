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

func TestMilliCelsiusFormatTenths(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   MilliCelsius
		want string
	}{
		{name: "zero", in: 0, want: "0.0"},
		{name: "exact tenth", in: 32500, want: "32.5"},
		{name: "rounds down", in: 32540, want: "32.5"},
		{name: "rounds half up", in: 32550, want: "32.6"},
		{name: "ds18b20 step", in: 32562, want: "32.6"},
		{name: "carries into whole", in: 39960, want: "40.0"},
		{name: "whole degree", in: 125 * Degree, want: "125.0"},
		{name: "negative", in: -10125, want: "-10.1"},
		{name: "negative rounds half away from zero", in: -10150, want: "-10.2"},
		{name: "negative rounding to zero", in: -40, want: "0.0"},
		{name: "just below half a tenth", in: 49, want: "0.0"},
		{name: "half a tenth", in: 50, want: "0.1"},
		{name: "negative half a tenth", in: -50, want: "-0.1"},
		{name: "negative below one degree", in: -62, want: "-0.1"},
		{name: "min int32", in: math.MinInt32, want: "-2147483.6"},
		{name: "max int32", in: math.MaxInt32, want: "2147483.6"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.in.FormatTenths(); got != tt.want {
				t.Errorf("MilliCelsius(%d).FormatTenths() = %q, want %q", int32(tt.in), got, tt.want)
			}
		})
	}
}
