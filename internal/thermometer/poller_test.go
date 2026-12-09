package thermometer

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/tamachi-go/kandogo/internal/romcode"
	"github.com/tamachi-go/kandogo/internal/scratchpad"
	"github.com/tamachi-go/kandogo/internal/temperature"
)

// poll 起動から after 経ったときの Poll と、その結果の期待値
type poll struct {
	after  time.Duration
	wantOK bool
	want   []Result
}

func TestPoller(t *testing.T) {
	t.Parallel()

	water := romcode.Code{0x28, 0xFF, 0x64, 0x1E, 0x8F, 0x16, 0x03, 0xF2}
	sake := romcode.Code{0x28, 0xFF, 0x64, 0x1E, 0x8F, 0x16, 0x04, 0x71}
	// valid 25.062℃ のスクラッチパッド
	valid := []byte{0x91, 0x01, 0x4B, 0x46, 0x7F, 0xFF, 0x0F, 0x10, 0x25}
	const want = temperature.MilliCelsius(25062)
	start := time.Date(2026, time.November, 18, 0, 0, 0, 0, time.UTC)
	errNoPresence := errors.New("no presence")

	tests := []struct {
		name          string
		interval      time.Duration
		powerBit      byte
		notConverting int
		selectErrs    []error
		reads         []byte
		polls         []poll
		// wantWritten 全 Poll のあとにバスへ書いたコマンド
		wantWritten []byte
	}{
		{
			name:     "reads after conversion wait",
			interval: time.Second,
			powerBit: 1,
			reads:    slices.Concat(valid, valid),
			polls: []poll{
				{after: 0},
				// ConversionTime ちょうどや、start の待ちの下限（約 4ms）を足しただけでは、変換を終えていないことがある
				{after: ConversionTime},
				{after: ConversionTime + 5*time.Millisecond},
				{after: conversionWait - time.Millisecond},
				{after: conversionWait, wantOK: true, want: []Result{{Temp: want}, {Temp: want}}},
			},
			wantWritten: []byte{readPowerSupply, convertT, readScratchpad, readScratchpad},
		},
		{
			name:     "waits interval before next conversion",
			interval: time.Second,
			powerBit: 1,
			reads:    slices.Concat(valid, valid),
			polls: []poll{
				{after: 0},
				{after: conversionWait, wantOK: true, want: []Result{{Temp: want}, {Temp: want}}},
				{after: time.Second - time.Millisecond},
				{after: time.Second},
			},
			wantWritten: []byte{readPowerSupply, convertT, readScratchpad, readScratchpad, readPowerSupply, convertT},
		},
		{
			name:     "interval shorter than conversion time",
			interval: time.Millisecond,
			powerBit: 1,
			reads:    slices.Concat(valid, valid),
			polls: []poll{
				{after: 0},
				{after: time.Millisecond},
				{after: conversionWait, wantOK: true, want: []Result{{Temp: want}, {Temp: want}}},
				// 変換を始めさせてから ConversionTime 経っているので、すぐ次の変換を始める
				{after: conversionWait + time.Millisecond},
			},
			wantWritten: []byte{readPowerSupply, convertT, readScratchpad, readScratchpad, readPowerSupply, convertT},
		},
		{
			// interval が ConversionTime より短くても、失敗したときは ConversionTime ごとに始め直す（1-Wire の通信でメインループを毎回止めない）
			name:     "interval shorter than conversion time retries a failed start after conversion time",
			interval: time.Millisecond,
			powerBit: 0,
			polls: []poll{
				{after: 0, wantOK: true, want: []Result{{Err: ErrParasitePower}, {Err: ErrParasitePower}}},
				{after: time.Millisecond},
				{after: ConversionTime - time.Millisecond},
				{after: ConversionTime, wantOK: true, want: []Result{{Err: ErrParasitePower}, {Err: ErrParasitePower}}},
			},
			wantWritten: []byte{readPowerSupply, readPowerSupply},
		},
		{
			name:     "missing sensor",
			interval: time.Second,
			powerBit: 1,
			reads:    valid,
			polls: []poll{
				{after: 0},
				{
					after:  conversionWait,
					wantOK: true,
					want:   []Result{{Temp: want}, {Err: scratchpad.ErrNoResponse}},
				},
			},
			wantWritten: []byte{readPowerSupply, convertT, readScratchpad, readScratchpad},
		},
		{
			name:       "select fails while reading one sensor",
			interval:   time.Second,
			powerBit:   1,
			selectErrs: []error{nil, nil, errNoPresence, nil},
			reads:      valid,
			polls: []poll{
				{after: 0},
				{
					after:  conversionWait,
					wantOK: true,
					want:   []Result{{Err: errNoPresence}, {Temp: want}},
				},
			},
			// 選べなかったセンサーには Read Scratchpad を送らない
			wantWritten: []byte{readPowerSupply, convertT, readScratchpad},
		},
		{
			name:       "convert fails every sensor and retries after interval",
			interval:   time.Second,
			powerBit:   1,
			selectErrs: []error{nil, errNoPresence},
			reads:      slices.Concat(valid, valid),
			polls: []poll{
				{
					after:  0,
					wantOK: true,
					want:   []Result{{Err: errNoPresence}, {Err: errNoPresence}},
				},
				{after: ConversionTime},
				{after: time.Second},
				{after: time.Second + conversionWait, wantOK: true, want: []Result{{Temp: want}, {Temp: want}}},
			},
			wantWritten: []byte{
				readPowerSupply,
				readPowerSupply, convertT, readScratchpad, readScratchpad,
			},
		},
		{
			name:          "conversion not started fails every sensor and retries after interval",
			interval:      time.Second,
			powerBit:      1,
			notConverting: convertStartPolls,
			polls: []poll{
				{
					after:  0,
					wantOK: true,
					want:   []Result{{Err: ErrNotConverting}, {Err: ErrNotConverting}},
				},
				// 前回の値が残るスクラッチパッドは読まない
				{after: ConversionTime},
				{
					after:  time.Second,
					wantOK: true,
					want:   []Result{{Err: ErrNotConverting}, {Err: ErrNotConverting}},
				},
			},
			wantWritten: []byte{readPowerSupply, convertT, readPowerSupply, convertT},
		},
		{
			name:     "parasite power fails every sensor and retries after interval",
			interval: time.Second,
			powerBit: 0,
			polls: []poll{
				{
					after:  0,
					wantOK: true,
					want:   []Result{{Err: ErrParasitePower}, {Err: ErrParasitePower}},
				},
				{after: ConversionTime},
				{
					after:  time.Second,
					wantOK: true,
					want:   []Result{{Err: ErrParasitePower}, {Err: ErrParasitePower}},
				},
			},
			wantWritten: []byte{readPowerSupply, readPowerSupply},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			bus := &fakeBus{
				powerBit:      tt.powerBit,
				notConverting: tt.notConverting,
				selectErrs:    slices.Clone(tt.selectErrs),
				reads:         tt.reads,
			}
			p := NewPoller(bus, tt.interval, water, sake)
			for _, step := range tt.polls {
				got, ok := p.Poll(start.Add(step.after))
				if ok != step.wantOK {
					t.Fatalf("Poll(+%v) ok = %v, want %v", step.after, ok, step.wantOK)
				}
				assertResults(t, step.after, got, step.want)
			}
			if !bytes.Equal(bus.written, tt.wantWritten) {
				t.Errorf("written = % X, want % X", bus.written, tt.wantWritten)
			}
		})
	}
}

func assertResults(t *testing.T, after time.Duration, got, want []Result) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("Poll(+%v) = %v, want %v", after, got, want)
	}
	for i := range want {
		if got[i].Temp != want[i].Temp || !errors.Is(got[i].Err, want[i].Err) {
			t.Errorf("Poll(+%v)[%d] = %+v, want %+v", after, i, got[i], want[i])
		}
	}
}
