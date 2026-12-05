// Package romcode 1-Wire デバイスの 64 ビット ROM コード
package romcode

import (
	"encoding/hex"
	"errors"
	"fmt"
	"slices"

	"github.com/tamachi-go/kandogo/internal/crc8"
)

// Size ROM コードのバイト数
const Size = 8

// FamilyDS18B20 DS18B20 のファミリーコード（ROM コードの先頭バイト）
const FamilyDS18B20 = 0x28

var (
	// ErrSize ROM コードが 8 バイトでない
	ErrSize = errors.New("rom code must be 8 bytes")
	// ErrCRC ROM コードの CRC が合わない
	ErrCRC = errors.New("rom code CRC mismatch")
	// ErrNotDS18B20 DS18B20 以外のデバイス
	ErrNotDS18B20 = errors.New("not a DS18B20")
)

// Code 1-Wire デバイスの ROM コード（バスで送られる順: ファミリーコード、シリアル番号 6 バイト、CRC）
type Code [Size]byte

// ParseDS18B20 b を DS18B20 の ROM コードとして検証して返す
func ParseDS18B20(b []byte) (Code, error) {
	var c Code
	if len(b) != Size {
		return c, ErrSize
	}
	if crc8.Checksum(b) != 0 {
		return c, ErrCRC
	}
	if b[0] != FamilyDS18B20 {
		return c, ErrNotDS18B20
	}
	copy(c[:], b)
	return c, nil
}

// ParseDS18B20Hex 16 進数（大文字・小文字どちらも可、区切り文字なし）の s を DS18B20 の ROM コードとして検証して返す
//
// 16 進数として読めないときは encoding/hex のエラー（hex.ErrLength・hex.InvalidByteError）を包んで返す
func ParseDS18B20Hex(s string) (Code, error) {
	b, err := hex.DecodeString(s)
	if err != nil {
		return Code{}, fmt.Errorf("rom code: %w", err)
	}
	return ParseDS18B20(b)
}

// String ROM コードをバスで送られる順の16進数（小文字）にする
func (c Code) String() string {
	return hex.EncodeToString(c[:])
}

// AppendNew known にないものだけを found から足して返す
func AppendNew(known []Code, found ...Code) []Code {
	for _, c := range found {
		if !slices.Contains(known, c) {
			known = append(known, c)
		}
	}
	return known
}
