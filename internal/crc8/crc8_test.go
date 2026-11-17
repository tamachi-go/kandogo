package crc8

import "testing"

func TestChecksum(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   []byte
		want byte
	}{
		{name: "empty", in: nil, want: 0},
		// Maxim Application Note 27 の例
		{name: "app note 27 ROM without CRC", in: []byte{0x02, 0x1C, 0xB8, 0x01, 0x00, 0x00, 0x00}, want: 0xA2},
		{name: "app note 27 ROM with CRC", in: []byte{0x02, 0x1C, 0xB8, 0x01, 0x00, 0x00, 0x00, 0xA2}, want: 0},
		{name: "DS18B20 power-on scratchpad", in: []byte{0x50, 0x05, 0x4B, 0x46, 0x7F, 0xFF, 0x0C, 0x10}, want: 0x1C},
		{name: "all ones", in: []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}, want: 0x63},
		{name: "all zeros", in: make([]byte, 9), want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := Checksum(tt.in); got != tt.want {
				t.Errorf("Checksum(% X) = %#02x, want %#02x", tt.in, got, tt.want)
			}
		})
	}
}
