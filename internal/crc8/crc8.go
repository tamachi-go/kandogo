// Package crc8 1-Wire（Dallas/Maxim）の CRC-8
package crc8

// reflectedPolynomial x^8 + x^5 + x^4 + 1 をビット反転したもの（1-Wire は LSB から送るため）
const reflectedPolynomial = 0x8C

const bitsPerByte = 8

// Checksum data の CRC-8 を返す
//
// 末尾に CRC が付いたデータ全体を渡すと、壊れていなければ 0 になる
func Checksum(data []byte) byte {
	var crc byte
	for _, b := range data {
		for range bitsPerByte {
			mix := (crc ^ b) & 1
			crc >>= 1
			if mix != 0 {
				crc ^= reflectedPolynomial
			}
			b >>= 1
		}
	}
	return crc
}
