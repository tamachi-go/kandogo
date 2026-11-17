// Package temperature 温度の型と表示
package temperature

import (
	"strconv"
	"strings"
)

// MilliCelsius 温度（1/1000 ℃）
//
// RP2040 には FPU がないので浮動小数点ではなく整数で持つ
type MilliCelsius int32

// Degree 1 ℃
const Degree MilliCelsius = 1000

// fractionDigits Degree の桁数に合わせた小数点以下の桁数
const fractionDigits = 3

// String 温度を "-12.345" のような ℃ 単位の10進数にする
func (t MilliCelsius) String() string {
	// int32 の最小値でも符号を反転して溢れないよう int64 で扱う
	v := int64(t)
	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	}
	whole := strconv.FormatInt(v/int64(Degree), 10)
	frac := strconv.FormatInt(v%int64(Degree), 10)
	return sign + whole + "." + strings.Repeat("0", fractionDigits-len(frac)) + frac
}
