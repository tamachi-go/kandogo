package romcode

import (
	"errors"
	"slices"
	"testing"
)

// sensor CRC の合った DS18B20 の ROM コード
func sensor() Code {
	return Code{0x28, 0xFF, 0x64, 0x1E, 0x8F, 0x16, 0x03, 0xF2}
}

func TestParseDS18B20(t *testing.T) {
	t.Parallel()

	sensorA := sensor()

	tests := []struct {
		name    string
		in      []byte
		want    Code
		wantErr error
	}{
		{name: "valid", in: sensorA[:], want: sensorA},
		{name: "too short", in: sensorA[:7], wantErr: ErrSize},
		{name: "too long", in: append(sensorA[:], 0x00), wantErr: ErrSize},
		{name: "crc mismatch", in: []byte{0x28, 0xFF, 0x64, 0x1E, 0x8F, 0x16, 0x03, 0xF3}, wantErr: ErrCRC},
		// Maxim Application Note 27 の例（ファミリーコード 0x02）
		{name: "other family", in: []byte{0x02, 0x1C, 0xB8, 0x01, 0x00, 0x00, 0x00, 0xA2}, wantErr: ErrNotDS18B20},
		{name: "all zeros", in: make([]byte, Size), wantErr: ErrNotDS18B20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseDS18B20(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ParseDS18B20(% X) error = %v, want %v", tt.in, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParseDS18B20(% X) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestCodeString(t *testing.T) {
	t.Parallel()

	sensorA := sensor()

	tests := []struct {
		name string
		in   Code
		want string
	}{
		{name: "sensor", in: sensorA, want: "28ff641e8f1603f2"},
		{name: "zero", in: Code{}, want: "0000000000000000"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.in.String(); got != tt.want {
				t.Errorf("Code.String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAppendNew(t *testing.T) {
	t.Parallel()

	sensorA := sensor()
	sensorB := Code{0x28, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x00}

	tests := []struct {
		name  string
		known []Code
		found []Code
		want  []Code
	}{
		{name: "nothing known", known: nil, found: []Code{sensorA, sensorB}, want: []Code{sensorA, sensorB}},
		{name: "nothing found", known: []Code{sensorA}, found: nil, want: []Code{sensorA}},
		{name: "already known", known: []Code{sensorA}, found: []Code{sensorA}, want: []Code{sensorA}},
		{name: "keeps known order", known: []Code{sensorB}, found: []Code{sensorA, sensorB}, want: []Code{sensorB, sensorA}},
		{name: "duplicate in found", known: nil, found: []Code{sensorA, sensorA}, want: []Code{sensorA}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := AppendNew(slices.Clone(tt.known), tt.found...); !slices.Equal(got, tt.want) {
				t.Errorf("AppendNew(%v, %v) = %v, want %v", tt.known, tt.found, got, tt.want)
			}
		})
	}
}
