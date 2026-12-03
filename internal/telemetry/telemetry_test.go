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

// readOK 読めた温度 t の読み取り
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
		{name: "zero value", in: Record{}, want: "log,0.0,selecting,0.0,0.0,0.0,,0,0,"},
		{name: "heating", in: heating, want: "log,83.4,heating,50.0,58.6,41.3,56.5,1000,1,"},
		{name: "water probe error", in: waterError, want: "log,83.4,heating,50.0,err,41.3,56.5,1000,1,"},
		{name: "stopped", in: stopped, want: "log,83.4,stopped,50.0,58.6,41.3,,0,0,water too hot"},
		{name: "negative uptime", in: Record{Uptime: -time.Second}, want: "log,0.0,selecting,0.0,0.0,0.0,,0,0,"},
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

func TestHeaderMatchesLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   Record
	}{
		{name: "zero value", in: Record{}},
		{name: "stopped", in: Record{State: ui.Stopped, Stop: safety.HoldingTimeout}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			want := strings.Count(Header, separator)
			if got := strings.Count(tt.in.Line(), separator); got != want {
				t.Errorf("Line() has %d separators, want %d (same as Header %q)", got, want, Header)
			}
			if !strings.HasPrefix(tt.in.Line(), Prefix+separator) {
				t.Errorf("Line() = %q, want prefix %q", tt.in.Line(), Prefix+separator)
			}
		})
	}
}
