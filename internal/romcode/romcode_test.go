package romcode

import (
	"encoding/hex"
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

func TestParseDS18B20Hex(t *testing.T) {
	t.Parallel()

	sensorA := sensor()

	tests := []struct {
		name    string
		in      string
		want    Code
		wantErr error
	}{
		{name: "valid lower case", in: "28ff641e8f1603f2", want: sensorA},
		{name: "valid upper case", in: "28FF641E8F1603F2", want: sensorA},
		{name: "valid mixed case", in: "28Ff641E8f1603F2", want: sensorA},
		// 実機の DS18B20 から cmd/thermo で読んだ ROM コード
		{name: "real probe", in: "28a3d02000000035", want: Code{0x28, 0xA3, 0xD0, 0x20, 0x00, 0x00, 0x00, 0x35}},
		{name: "empty", in: "", wantErr: ErrSize},
		{name: "too short", in: "28ff641e8f1603", wantErr: ErrSize},
		{name: "too long", in: "28ff641e8f1603f200", wantErr: ErrSize},
		{name: "odd length", in: "28ff641e8f1603f", wantErr: hex.ErrLength},
		{name: "not hex", in: "28ff641e8f1603g2", wantErr: hex.InvalidByteError('g')},
		{name: "colon separators", in: "28:ff:64:1e:8f:16:03:f2", wantErr: hex.InvalidByteError(':')},
		{name: "space separators", in: "28 ff 64 1e 8f 16 03 f2", wantErr: hex.InvalidByteError(' ')},
		{name: "0x prefix", in: "0x28ff641e8f1603f2", wantErr: hex.InvalidByteError('x')},
		{name: "surrounding space", in: " 28ff641e8f1603f2", wantErr: hex.InvalidByteError(' ')},
		{name: "crc mismatch", in: "28ff641e8f1603f3", wantErr: ErrCRC},
		// Maxim Application Note 27 の例（ファミリーコード 0x02）
		{name: "other family", in: "021cb801000000a2", wantErr: ErrNotDS18B20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseDS18B20Hex(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ParseDS18B20Hex(%q) error = %v, want %v", tt.in, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParseDS18B20Hex(%q) = %v, want %v", tt.in, got, tt.want)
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
