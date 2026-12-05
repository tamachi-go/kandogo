package telemetry

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/thermometer"
	"github.com/tamachi-go/kandogo/internal/timeprop"
	"github.com/tamachi-go/kandogo/internal/ui"
)

func readOK(t temperature.MilliCelsius) thermometer.Result {
	return thermometer.Result{Temp: t}
}

func TestRecordLine(t *testing.T) {
	t.Parallel()

	heating := Record{
		Uptime:        83456 * time.Millisecond,
		State:         ui.Heating,
		Target:        50 * temperature.Degree,
		Water:         readOK(58562),
		Sake:          readOK(41250),
		WaterSetpoint: 56500,
		Aiming:        true,
		Duty:          timeprop.Full,
		On:            true,
		Stop:          safety.None,
	}
	waterError := heating
	waterError.Water = thermometer.Result{Temp: 85 * temperature.Degree, Err: errors.New("crc mismatch")}
	// 氷水などで 0℃ を下回る読み取り（DS18B20 は −55℃ まで測れる）
	belowZero := heating
	belowZero.Water = readOK(-5125)
	belowZero.Sake = readOK(-62)
	// 丸めて 0 になる負の値は "-0.0" にしない
	roundsToZero := heating
	roundsToZero.Water = readOK(-40)
	sakeError := heating
	sakeError.Sake = thermometer.Result{Temp: -10 * temperature.Degree, Err: errors.New("no presence")}
	bothErrors := heating
	bothErrors.State = ui.Stopped
	bothErrors.Water = thermometer.Result{Err: errors.New("crc mismatch")}
	bothErrors.Sake = thermometer.Result{Err: errors.New("no presence")}
	bothErrors.Aiming = false
	bothErrors.Duty = timeprop.Off
	bothErrors.On = false
	bothErrors.Stop = safety.WaterSensorFault
	stopped := heating
	stopped.State = ui.Stopped
	stopped.Aiming = false
	stopped.Duty = timeprop.Off
	stopped.On = false
	stopped.Stop = safety.WaterTooHot

	tests := []struct {
		name string
		in   Record
		want string
	}{
		{
			name: "zero value",
			in:   Record{},
			want: "level=info msg=state t=0.0 state=selecting target=0.0 water=0.0 sake=0.0 duty=0 on=0",
		},
		{
			name: "heating",
			in:   heating,
			want: "level=info msg=state t=83.4 state=heating target=50.0 water=58.6 sake=41.3 water_target=56.5 duty=1000 on=1",
		},
		{
			name: "water probe error",
			in:   waterError,
			want: "level=info msg=state t=83.4 state=heating target=50.0 water=err sake=41.3 water_target=56.5 duty=1000 on=1",
		},
		{
			name: "below zero",
			in:   belowZero,
			want: "level=info msg=state t=83.4 state=heating target=50.0 water=-5.1 sake=-0.1 water_target=56.5 duty=1000 on=1",
		},
		{
			name: "negative rounding to zero",
			in:   roundsToZero,
			want: "level=info msg=state t=83.4 state=heating target=50.0 water=0.0 sake=41.3 water_target=56.5 duty=1000 on=1",
		},
		{
			name: "sake probe error",
			in:   sakeError,
			want: "level=info msg=state t=83.4 state=heating target=50.0 water=58.6 sake=err water_target=56.5 duty=1000 on=1",
		},
		{
			name: "both probe errors",
			in:   bothErrors,
			want: `level=warn msg=state t=83.4 state=stopped target=50.0 water=err sake=err duty=0 on=0` +
				` stop="water sensor fault"`,
		},
		{
			name: "stopped",
			in:   stopped,
			want: `level=warn msg=state t=83.4 state=stopped target=50.0 water=58.6 sake=41.3 duty=0 on=0` +
				` stop="water too hot"`,
		},
		{
			name: "negative uptime",
			in:   Record{Uptime: -time.Second},
			want: "level=info msg=state t=0.0 state=selecting target=0.0 water=0.0 sake=0.0 duty=0 on=0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.in.Line(); got != tt.want {
				t.Errorf("Line() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLevel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   safety.Reason
		want string
	}{
		{name: "not stopped", in: safety.None, want: "info"},
		{name: "water too hot", in: safety.WaterTooHot, want: "warn"},
		{name: "sensor fault", in: safety.WaterSensorFault, want: "warn"},
		{name: "holding timeout", in: safety.HoldingTimeout, want: "warn"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := level(tt.in); got != tt.want {
				t.Errorf("level(%v) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestQuotedField(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "plain", in: "heating", want: " k=heating"},
		{name: "empty", in: "", want: ` k=""`},
		{name: "space", in: "water too hot", want: ` k="water too hot"`},
		{name: "equals", in: "a=b", want: ` k="a=b"`},
		{name: "quote", in: `say "hi"`, want: ` k="say \"hi\""`},
		{name: "backslash in quoted", in: `a\b c`, want: ` k="a\\b c"`},
		{name: "backslash alone", in: `a\b`, want: ` k=a\b`},
		{name: "newline", in: "a\nb", want: ` k="a\nb"`},
		{name: "carriage return and tab", in: "a\r\tb", want: ` k="a\r\tb"`},
		{name: "nul", in: "a\x00b", want: ` k="a\u0000b"`},
		{name: "escape", in: "a\x1bb", want: ` k="a\u001bb"`},
		{name: "unit separator", in: "a\x1f", want: ` k="a\u001f"`},
		{name: "del stays as is", in: "a\x7f", want: " k=a\x7f"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var b strings.Builder
			quotedField(&b, "k", tt.in)
			if got := b.String(); got != tt.want {
				t.Errorf("quotedField(%q) wrote %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
