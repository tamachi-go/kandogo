// Package telemetry 制御の調整のため、温度を測るたびの状態をシリアルに出す CSV の 1 行を作る
//
// どの行も Prefix で始まるので、シリアルのほかの出力から grep で取り出せる
// 浮動小数は使わない（RP2040 に FPU がないため）
package telemetry

import (
	"strconv"
	"strings"
	"time"

	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/thermometer"
	"github.com/tamachi-go/kandogo/internal/timeprop"
	"github.com/tamachi-go/kandogo/internal/ui"
)

// Prefix 行の先頭の列
const Prefix = "log"

// Header 起動時に一度だけ出す列の名前の行（Record.Line の列と同じ並び）
const Header = Prefix + ",t_s,state,target,water,sake,water_target,duty,on,stop"

const (
	// separator 列の区切り
	separator = ","
	// readError 温度が読めなかった列に出す値
	readError = "err"
	// tenthOfSecond 経過時間を出す刻み
	tenthOfSecond = 100 * time.Millisecond
	// tenthsPerSecond 1 秒あたりの tenthOfSecond の数
	tenthsPerSecond = int64(time.Second / tenthOfSecond)
	// gateOn / gateOff ゲートの状態の列に出す値（グラフにそのまま描けるよう数字にする）
	gateOn  = "1"
	gateOff = "0"
	// decimal 整数を出すときの基数
	decimal = 10
)

// Record 温度を測ったときの状態 1 回分
type Record struct {
	// Uptime 起動してからの時間
	Uptime time.Duration
	State  ui.State
	// Target 選んでいるプリセットの目標の酒温
	Target temperature.MilliCelsius
	// Water / Sake プローブが返したそのままの読み取り（safety が除く跳んだ値も含む）
	Water thermometer.Result
	Sake  thermometer.Result
	// WaterSetpoint bath が狙っている水温の目標（Aiming が false なら空の列にする）
	WaterSetpoint temperature.MilliCelsius
	Aiming        bool
	// Duty ゲートを動かしている出力率
	Duty timeprop.Permille
	// On ゲートが High（ヒーター ON）か
	On bool
	// Stop safety が止めた理由（None なら空の列にする）
	Stop safety.Reason
}

// Line r を Header と同じ並びの CSV の 1 行にする（改行は付けない）
//
// 温度は小数 1 桁の ℃、経過時間は小数 1 桁の秒（切り捨て）、出力率は ‰ で出す
func (r Record) Line() string {
	return strings.Join([]string{
		Prefix,
		seconds(r.Uptime),
		r.State.String(),
		r.Target.FormatTenths(),
		reading(r.Water),
		reading(r.Sake),
		setpoint(r.WaterSetpoint, r.Aiming),
		strconv.FormatInt(int64(r.Duty), decimal),
		gate(r.On),
		stop(r.Stop),
	}, separator)
}

// seconds d を "12.3" のような小数 1 桁の秒にする（負の値は 0 にする）
func seconds(d time.Duration) string {
	tenths := int64(max(d, 0) / tenthOfSecond)
	return strconv.FormatInt(tenths/tenthsPerSecond, decimal) + "." + strconv.FormatInt(tenths%tenthsPerSecond, decimal)
}

// reading 読めた温度は小数 1 桁の ℃ に、読めなかったら readError にする
func reading(r thermometer.Result) string {
	if r.Err != nil {
		return readError
	}
	return r.Temp.FormatTenths()
}

// setpoint 狙っていれば水温の目標を小数 1 桁の ℃ に、狙っていなければ空にする
func setpoint(t temperature.MilliCelsius, aiming bool) string {
	if !aiming {
		return ""
	}
	return t.FormatTenths()
}

// gate ゲートの状態を gateOn か gateOff にする
func gate(on bool) string {
	if on {
		return gateOn
	}
	return gateOff
}

// stop 止めていなければ空に、止めていれば理由にする
func stop(r safety.Reason) string {
	if r == safety.None {
		return ""
	}
	return r.String()
}
