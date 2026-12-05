// Package temperature 温度の型と表示
package temperature

import (
	"strconv"
	"strings"
)

// MilliCelsius 温度（1/1000℃）
//
// RP2040 には FPU がないので浮動小数点ではなく整数で持つ
type MilliCelsius int32

// Degree 1℃
const Degree MilliCelsius = 1000

const (
	// fractionDigits Degree の桁数に合わせた小数点以下の桁数
	fractionDigits = 3
	decimal        = 10
)

// String 温度を "-12.345" のような ℃ 単位の10進数にする
func (t MilliCelsius) String() string {
	// int32 の最小値でも符号を反転して溢れないよう int64 で扱う
	v := int64(t)
	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	}
	whole := strconv.FormatInt(v/int64(Degree), decimal)
	frac := strconv.FormatInt(v%int64(Degree), decimal)
	return sign + whole + "." + strings.Repeat("0", fractionDigits-len(frac)) + frac
}

const (
	// tenthsPerDegree 1℃ を 0.1℃ 刻みにしたときの数
	tenthsPerDegree = 10
	// milliPerTenth 0.1℃ あたりの MilliCelsius
	milliPerTenth = int64(Degree) / tenthsPerDegree
	// halfTenth 0.1℃ 未満を四捨五入するときに足す 0.05℃
	halfTenth = milliPerTenth / 2
)

// FormatTenths 温度を小数 1 桁に四捨五入して "-12.3" のような ℃ 単位の10進数にする
//
// 丸めて 0 になる負の値は "-0.0" ではなく "0.0" にする
func (t MilliCelsius) FormatTenths() string {
	v := int64(t)
	half := halfTenth
	if v < 0 {
		half = -half
	}
	// Go の整数除算は 0 方向に切り捨てるので、符号に合わせて半分足すと 0 から遠い方へ四捨五入になる
	tenths := (v + half) / milliPerTenth
	sign := ""
	if tenths < 0 {
		sign = "-"
		tenths = -tenths
	}
	whole := strconv.FormatInt(tenths/tenthsPerDegree, decimal)
	frac := strconv.FormatInt(tenths%tenthsPerDegree, decimal)
	return sign + whole + "." + frac
}
