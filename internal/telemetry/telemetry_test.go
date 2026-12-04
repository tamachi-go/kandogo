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
		{name: "zero value", in: Record{}, want: "log,0.0,selecting,0.0,0.0,0.0,,0,0,"},
		{name: "heating", in: heating, want: "log,83.4,heating,50.0,58.6,41.3,56.5,1000,1,"},
		{name: "water probe error", in: waterError, want: "log,83.4,heating,50.0,err,41.3,56.5,1000,1,"},
		{name: "below zero", in: belowZero, want: "log,83.4,heating,50.0,-5.1,-0.1,56.5,1000,1,"},
		{name: "negative rounding to zero", in: roundsToZero, want: "log,83.4,heating,50.0,0.0,41.3,56.5,1000,1,"},
		{name: "sake probe error", in: sakeError, want: "log,83.4,heating,50.0,58.6,err,56.5,1000,1,"},
		{name: "both probe errors", in: bothErrors, want: "log,83.4,stopped,50.0,err,err,,0,0,water sensor fault"},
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
