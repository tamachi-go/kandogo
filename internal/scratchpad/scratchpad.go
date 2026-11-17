// Package scratchpad DS18B20 のスクラッチパッドを検証して温度にする
//
// 読めた値を安全判定に使えるよう、通信や変換の失敗を疑える値はエラーにする
package scratchpad

import (
	"errors"

	"github.com/tamachi-go/kandogo/internal/crc8"
	"github.com/tamachi-go/kandogo/internal/temperature"
)

// Size スクラッチパッドのバイト数（末尾 1 バイトは CRC）
const Size = 9

// スクラッチパッド内の位置
const (
	tempLSB     = 0
	tempMSB     = 1
	config      = 4
	countRemain = 6
)

const (
	// configFixedMask / configFixedBits 設定レジスタの固定ビット（bit7 が 0、bit4..0 が 1）
	configFixedMask = 0x9F
	configFixedBits = 0x1F
	// configResolutionShift 設定レジスタの分解能ビット（R1 R0）の位置
	configResolutionShift = 5
	resolutionBits        = 0x03
)

// undefinedBits9Bit 9 ビット分解能で温度の値として未定義な下位ビット
//
// 分解能が 1 ビット上がるごとに 1 ビット減る
const undefinedBits9Bit uint16 = 0x07

const (
	bitsPerByte = 8
	// signBit / registerSpan 温度レジスタは 16 ビットの 2 の補数
	signBit      = 0x8000
	registerSpan = 1 << 16
	// rawPerDegree 温度レジスタの 1 ℃ あたりの値（12 ビットで 1/16 ℃ 刻み）
	rawPerDegree = 16
	// powerOnRaw 電源投入時の温度レジスタの値（+85 ℃）
	powerOnRaw = 0x0550
	// powerOnCountRemain 電源投入時の COUNT REMAIN（byte6）
	//
	// データシートでは byte6 は予約領域で値の保証はない
	// 純正品では電源投入時に 0x0C、変換後は 0x10 - (温度の下位 4 ビット) になり、
	// 本物の 85.0 ℃ の変換結果では 0x10 になることを前提に、85 ℃ が電源投入値か見分ける
	// 互換品などで誤判定しても、どちらの向きでもヒーター停止側に倒れる
	// （変換された 85 ℃ をエラーにするか、電源投入値の 85 ℃ を返して水温の上限を超えるか）
	powerOnCountRemain = 0x0C
)

const (
	// idleByte 誰も応答しないと、プルアップでデータ線が High のまま読める
	idleByte = 0xFF
	// lowByte データ線が Low のまま読める
	lowByte = 0x00
)

const (
	// MinValid DS18B20 の測定範囲の下限
	MinValid = -55 * temperature.Degree
	// MaxValid DS18B20 の測定範囲の上限
	MaxValid = 125 * temperature.Degree
)

var (
	// ErrSize スクラッチパッドが 9 バイトでない
	ErrSize = errors.New("scratchpad must be 9 bytes")
	// ErrNoResponse 全バイトが 0xFF（センサーが応答していない、外れている）
	ErrNoResponse = errors.New("no response (all 0xFF)")
	// ErrBusLow 全バイトが 0x00（データ線が GND に落ちている）
	//
	// CRC も 0 になり CRC では弾けない
	ErrBusLow = errors.New("bus stuck low (all 0x00)")
	// ErrCRC CRC が合わない
	ErrCRC = errors.New("scratchpad CRC mismatch")
	// ErrConfig 設定レジスタの固定ビットが合わない（CRC が偶然合った壊れたデータなど）
	ErrConfig = errors.New("invalid config register")
	// ErrPowerOnReset 電源投入時の 85 ℃ のまま（変換されていない、途中でリセットされた）
	ErrPowerOnReset = errors.New("power-on reset value (85 C), conversion missed")
	// ErrOutOfRange DS18B20 の測定範囲（-55..125 ℃）の外
	ErrOutOfRange = errors.New("out of sensor range (-55..125 C)")
)

// Decode スクラッチパッド sp を検証して温度を返す
func Decode(sp []byte) (temperature.MilliCelsius, error) {
	if err := validate(sp); err != nil {
		return 0, err
	}

	raw := uint16(sp[tempMSB])<<bitsPerByte | uint16(sp[tempLSB])
	if raw == powerOnRaw && sp[countRemain] == powerOnCountRemain {
		return 0, ErrPowerOnReset
	}

	// R1 R0 = 0..3 が 9..12 ビット
	resolution := (sp[config] >> configResolutionShift) & resolutionBits
	raw &^= undefinedBits9Bit >> resolution

	t := temperature.MilliCelsius(signed(raw)) * temperature.Degree / rawPerDegree
	if t < MinValid || t > MaxValid {
		return 0, ErrOutOfRange
	}
	return t, nil
}

func signed(raw uint16) int32 {
	v := int32(raw)
	if raw&signBit != 0 {
		v -= registerSpan
	}
	return v
}

func validate(sp []byte) error {
	if len(sp) != Size {
		return ErrSize
	}
	if allBytes(sp, idleByte) {
		return ErrNoResponse
	}
	if allBytes(sp, lowByte) {
		return ErrBusLow
	}
	if crc8.Checksum(sp) != 0 {
		return ErrCRC
	}
	if sp[config]&configFixedMask != configFixedBits {
		return ErrConfig
	}
	return nil
}

func allBytes(b []byte, v byte) bool {
	for _, x := range b {
		if x != v {
			return false
		}
	}
	return true
}
