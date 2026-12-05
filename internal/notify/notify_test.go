package notify

import (
	"slices"
	"testing"

	"github.com/tamachi-go/kandogo/internal/ui"
)

// recorder Perform が出力に対して行ったことを、呼ばれた順に記録する Sounds と Light
type recorder struct {
	calls []string
}

func (r *recorder) Alarm()   { r.calls = append(r.calls, "alarm") }
func (r *recorder) Reached() { r.calls = append(r.calls, "reached") }
func (r *recorder) Warning() { r.calls = append(r.calls, "warning") }
func (r *recorder) Click()   { r.calls = append(r.calls, "click") }
func (r *recorder) On()      { r.calls = append(r.calls, "on") }
func (r *recorder) Off()     { r.calls = append(r.calls, "off") }

// perform r を音と LED の両方にして Perform を呼び、行ったことを返す
func perform(action ui.Action, extended bool) []string {
	var r recorder
	Perform(action, extended, &r, &r)
	return r.calls
}

func TestPerform(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		action   ui.Action
		extended bool
		want     []string
	}{
		{name: "nothing", action: ui.NoAction, want: nil},
		{name: "start", action: ui.StartHeating, want: []string{"click"}},
		{name: "stop by user", action: ui.StopHeating | ui.LightOff, want: []string{"click", "off"}},
		{name: "clear fault", action: ui.ClearFault, want: []string{"click"}},
		{name: "extended", action: ui.ExtendHolding, extended: true, want: []string{"click"}},
		// 延長を頼まれても延ばせなかったら鳴らさない
		{name: "extend refused", action: ui.ExtendHolding, want: nil},
		{name: "reached", action: ui.PlayReached | ui.LightOn, want: []string{"reached", "on"}},
		{name: "warning", action: ui.PlayWarning, want: []string{"warning"}},
		{name: "stopped by fault", action: ui.StopHeating | ui.LightOff | ui.PlayAlarm, want: []string{"alarm", "off"}},
		// 決定した時点で酒温が目標以上なら、操作音より到達音
		{name: "start and reached", action: ui.StartHeating | ui.PlayReached | ui.LightOn, want: []string{"reached", "on"}},
		// 到達と同じループで止めたら異常音と消灯
		{
			name:   "reached and stopped",
			action: ui.PlayReached | ui.LightOn | ui.StopHeating | ui.LightOff | ui.PlayAlarm,
			want:   []string{"alarm", "off"},
		},
		{name: "alarm over warning", action: ui.PlayAlarm | ui.PlayWarning, want: []string{"alarm"}},
		{name: "reached over warning", action: ui.PlayReached | ui.PlayWarning, want: []string{"reached"}},
		{name: "warning over click", action: ui.PlayWarning | ui.ClearFault, extended: true, want: []string{"warning"}},
		{name: "light off over on", action: ui.LightOn | ui.LightOff, want: []string{"off"}},
		{name: "light on alone", action: ui.LightOn, want: []string{"on"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := perform(tt.action, tt.extended); !slices.Equal(got, tt.want) {
				t.Errorf("Perform(%#x, %v) = %v, want %v", tt.action, tt.extended, got, tt.want)
			}
		})
	}
}

// reference Perform の決め方を優先順位の表で書き直したもの（すべての組み合わせで突き合わせる）
func reference(action ui.Action, extended bool) []string {
	sounds := []struct {
		bit  ui.Action
		call string
	}{
		{bit: ui.PlayAlarm, call: "alarm"},
		{bit: ui.PlayReached, call: "reached"},
		{bit: ui.PlayWarning, call: "warning"},
	}
	lights := []struct {
		bit  ui.Action
		call string
	}{
		{bit: ui.LightOff, call: "off"},
		{bit: ui.LightOn, call: "on"},
	}
	const clicks = ui.StartHeating | ui.StopHeating | ui.ClearFault

	var calls []string
	sound := ""
	for _, s := range sounds {
		if action&s.bit != 0 {
			sound = s.call
			break
		}
	}
	if sound == "" && (action&clicks != 0 || extended) {
		sound = "click"
	}
	if sound != "" {
		calls = append(calls, sound)
	}
	for _, l := range lights {
		if action&l.bit != 0 {
			calls = append(calls, l.call)
			break
		}
	}
	return calls
}

func TestPerformMatchesReference(t *testing.T) {
	t.Parallel()

	// allActions ui.Action のビットをすべて立てた組み合わせの数（ClearFault が最上位のビット）
	const allActions = ui.ClearFault << 1
	tests := []struct {
		name     string
		extended bool
	}{
		{name: "not extended", extended: false},
		{name: "extended", extended: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for action := range allActions {
				got, want := perform(action, tt.extended), reference(action, tt.extended)
				if !slices.Equal(got, want) {
					t.Errorf("Perform(%#x, %v) = %v, want %v", action, tt.extended, got, want)
				}
			}
		})
	}
}
