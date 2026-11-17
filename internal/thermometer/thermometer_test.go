package thermometer

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/tamachi-go/kandogo/internal/romcode"
	"github.com/tamachi-go/kandogo/internal/scratchpad"
	"github.com/tamachi-go/kandogo/internal/temperature"
)

// fakeBus Select と Write を記録し、Read では reads を順に返す
//
// Select は selectErrs が残っていれば先頭から順に、尽きたら selectErr を返す
type fakeBus struct {
	selectErr  error
	selectErrs []error
	bit        byte
	reads      []byte
	selected   [][]byte
	written    []byte
}

func (b *fakeBus) Select(rom []byte) error {
	b.selected = append(b.selected, slices.Clone(rom))
	if len(b.selectErrs) > 0 {
		err := b.selectErrs[0]
		b.selectErrs = b.selectErrs[1:]
		return err
	}
	return b.selectErr
}

func (b *fakeBus) Write(v byte) {
	b.written = append(b.written, v)
}

func (b *fakeBus) Read() byte {
	// 応答がなければプルアップで 0xFF に読める
	if len(b.reads) == 0 {
		return 0xFF
	}
	v := b.reads[0]
	b.reads = b.reads[1:]
	return v
}

func (b *fakeBus) ReadBit() byte {
	return b.bit
}

type fakeSearcher struct {
	found [][]byte
	err   error
	cmd   byte
}

func (s *fakeSearcher) Search(cmd byte) ([][]byte, error) {
	s.cmd = cmd
	return s.found, s.err
}

func TestDiscover(t *testing.T) {
	t.Parallel()

	sensorA := romcode.Code{0x28, 0xFF, 0x64, 0x1E, 0x8F, 0x16, 0x03, 0xF2}
	sensorB := romcode.Code{0x28, 0xFF, 0x64, 0x1E, 0x8F, 0x16, 0x04, 0x71}
	errSearch := errors.New("search failed")

	tests := []struct {
		name     string
		found    [][]byte
		err      error
		known    []romcode.Code
		want     []romcode.Code
		wantErrs []error
	}{
		{
			name:  "two sensors",
			found: [][]byte{sensorA[:], sensorB[:]},
			want:  []romcode.Code{sensorA, sensorB},
		},
		{
			name:  "already known",
			found: [][]byte{sensorA[:], sensorB[:]},
			known: []romcode.Code{sensorB},
			want:  []romcode.Code{sensorB, sensorA},
		},
		{
			name:     "search error keeps known",
			err:      errSearch,
			known:    []romcode.Code{sensorA},
			want:     []romcode.Code{sensorA},
			wantErrs: []error{errSearch},
		},
		{
			name:     "skips invalid rom code",
			found:    [][]byte{{0x28, 0xFF, 0x64, 0x1E, 0x8F, 0x16, 0x03, 0x00}, sensorB[:]},
			want:     []romcode.Code{sensorB},
			wantErrs: []error{romcode.ErrCRC},
		},
		{
			name:     "skips other family",
			found:    [][]byte{{0x10, 0xFF, 0x64, 0x1E, 0x8F, 0x16, 0x03, 0x17}, sensorB[:]},
			want:     []romcode.Code{sensorB},
			wantErrs: []error{romcode.ErrNotDS18B20},
		},
		{
			name: "joins errors",
			found: [][]byte{
				{0x28, 0xFF, 0x64, 0x1E, 0x8F, 0x16, 0x03, 0x00},
				{0x10, 0xFF, 0x64, 0x1E, 0x8F, 0x16, 0x03, 0x17},
				sensorA[:],
			},
			want:     []romcode.Code{sensorA},
			wantErrs: []error{romcode.ErrCRC, romcode.ErrNotDS18B20},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := &fakeSearcher{found: tt.found, err: tt.err}
			got, err := Discover(s, slices.Clone(tt.known))
			if (err == nil) != (len(tt.wantErrs) == 0) {
				t.Errorf("Discover() error = %v, want %v", err, tt.wantErrs)
			}
			for _, want := range tt.wantErrs {
				if !errors.Is(err, want) {
					t.Errorf("Discover() error = %v, want it to wrap %v", err, want)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("Discover() = %v, want %v", got, tt.want)
			}
			if s.cmd != searchROM {
				t.Errorf("Search command = %#02x, want %#02x", s.cmd, searchROM)
			}
		})
	}
}

func TestCheckPower(t *testing.T) {
	t.Parallel()

	errNoPresence := errors.New("no presence")

	tests := []struct {
		name        string
		selectErr   error
		bit         byte
		wantWritten []byte
		wantErr     error
	}{
		{name: "all externally powered", bit: 1, wantWritten: []byte{0xB4}},
		{name: "parasite-powered device pulls low", bit: 0, wantWritten: []byte{0xB4}, wantErr: ErrParasitePower},
		{name: "no device writes nothing", selectErr: errNoPresence, bit: 1, wantErr: errNoPresence},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			bus := &fakeBus{selectErr: tt.selectErr, bit: tt.bit}
			if err := CheckPower(bus); !errors.Is(err, tt.wantErr) {
				t.Errorf("CheckPower() error = %v, want %v", err, tt.wantErr)
			}
			if len(bus.selected) != 1 || len(bus.selected[0]) != 0 {
				t.Errorf("selected = % X, want one empty selection (all devices)", bus.selected)
			}
			if !bytes.Equal(bus.written, tt.wantWritten) {
				t.Errorf("written = % X, want % X", bus.written, tt.wantWritten)
			}
		})
	}
}

func TestConvertAll(t *testing.T) {
	t.Parallel()

	errNoPresence := errors.New("no presence")

	tests := []struct {
		name        string
		selectErr   error
		wantWritten []byte
		wantErr     error
	}{
		{name: "skip rom then convert", wantWritten: []byte{0x44}},
		{name: "no device writes nothing", selectErr: errNoPresence, wantErr: errNoPresence},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			bus := &fakeBus{selectErr: tt.selectErr}
			if err := ConvertAll(bus); !errors.Is(err, tt.wantErr) {
				t.Errorf("ConvertAll() error = %v, want %v", err, tt.wantErr)
			}
			if len(bus.selected) != 1 || len(bus.selected[0]) != 0 {
				t.Errorf("selected = % X, want one empty selection (all devices)", bus.selected)
			}
			if !bytes.Equal(bus.written, tt.wantWritten) {
				t.Errorf("written = % X, want % X", bus.written, tt.wantWritten)
			}
		})
	}
}

func TestRead(t *testing.T) {
	t.Parallel()

	rom := romcode.Code{0x28, 0xFF, 0x64, 0x1E, 0x8F, 0x16, 0x03, 0xF2}
	errNoPresence := errors.New("no presence")

	tests := []struct {
		name        string
		selectErr   error
		reads       []byte
		want        temperature.MilliCelsius
		wantWritten []byte
		wantErr     error
	}{
		{
			name:        "valid",
			reads:       []byte{0x91, 0x01, 0x4B, 0x46, 0x7F, 0xFF, 0x0F, 0x10, 0x25},
			want:        25062,
			wantWritten: []byte{0xBE},
		},
		{
			name:        "sensor missing",
			wantWritten: []byte{0xBE},
			wantErr:     scratchpad.ErrNoResponse,
		},
		{
			name:        "power-on reset value",
			reads:       []byte{0x50, 0x05, 0x4B, 0x46, 0x7F, 0xFF, 0x0C, 0x10, 0x1C},
			wantWritten: []byte{0xBE},
			wantErr:     scratchpad.ErrPowerOnReset,
		},
		{
			name:        "crc mismatch",
			reads:       []byte{0x91, 0x01, 0x4B, 0x46, 0x7F, 0xFF, 0x0F, 0x10, 0x26},
			wantWritten: []byte{0xBE},
			wantErr:     scratchpad.ErrCRC,
		},
		{
			name:        "bus stuck low",
			reads:       make([]byte, scratchpad.Size),
			wantWritten: []byte{0xBE},
			wantErr:     scratchpad.ErrBusLow,
		},
		{name: "no device on bus", selectErr: errNoPresence, wantErr: errNoPresence},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			bus := &fakeBus{selectErr: tt.selectErr, reads: tt.reads}
			got, err := Read(bus, rom)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Read() error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("Read() = %v, want %v", got, tt.want)
			}
			if len(bus.selected) != 1 || !bytes.Equal(bus.selected[0], rom[:]) {
				t.Errorf("selected = % X, want [% X]", bus.selected, rom)
			}
			if !bytes.Equal(bus.written, tt.wantWritten) {
				t.Errorf("written = % X, want % X", bus.written, tt.wantWritten)
			}
		})
	}
}
