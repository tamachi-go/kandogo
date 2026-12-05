// Package telemetry 制御の調整のため、温度を測るたびの状態をシリアルに出す logfmt（key=value を空白で区切る）の 1 行を作る
//
// どの行も Marker を含むので、シリアルのほかの出力から grep で取り出せる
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

// Marker 状態の行の level の次に置くキーと値（slog などの logfmt に合わせ、行の種類を msg に入れる）
const Marker = "msg=state"

const (
	// lineCapacity 止めた理由まで入った長めの行が収まる長さ（超えても Builder が伸ばす）
	lineCapacity = 128
	// mustQuote 値にあれば " で囲む文字（囲まないと区切りと見分けられない。制御文字は needsQuote で別に見る）
	mustQuote = " =\""
	// unicodeEscape / hexDigits / nibbleBits / nibbleMask 制御文字を \u00XX と書くのに使う
	unicodeEscape = `\u00`
	hexDigits     = "0123456789abcdef"
	nibbleBits    = 4
	nibbleMask    = 0xf
	// levelKey / levelInfo / levelWarn 行の重大度（slog などに合わせた名前で、OTel の severity に割り当てられる）
	//
	// safety が止めているときだけ levelWarn にする
	levelKey  = "level="
	levelInfo = "info"
	levelWarn = "warn"
	// readError 温度が読めなかったときの値
	readError = "err"
	// tenthOfSecond 経過時間を出す刻み
	tenthOfSecond = 100 * time.Millisecond
	// tenthsPerSecond 1 秒あたりの tenthOfSecond の数
	tenthsPerSecond = int64(time.Second / tenthOfSecond)
	// gateOn / gateOff ゲートの状態の値（グラフにそのまま描けるよう数字にする）
	gateOn  = "1"
	gateOff = "0"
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
	// WaterSetpoint bath が狙っている水温の目標（Aiming が false なら water_target を出さない）
	WaterSetpoint temperature.MilliCelsius
	Aiming        bool
	// Duty ゲートを動かしている出力率
	Duty timeprop.Permille
	// On ゲートが High（ヒーター ON）か
	On bool
	// Stop safety が止めた理由（None なら stop を出さない）
	Stop safety.Reason
}

// Line r を level と Marker で始まる logfmt の 1 行にする（改行は付けない）
//
// t は起動からの小数 1 桁の秒（切り捨て）、温度は小数 1 桁の ℃、duty は ‰ で出す
// 読めなかった温度は err にし、当てはまらない water_target と stop はキーごと出さない
func (r Record) Line() string {
	var b strings.Builder
	b.Grow(lineCapacity)
	b.WriteString(levelKey)
	b.WriteString(level(r.Stop))
	b.WriteByte(' ')
	b.WriteString(Marker)
	field(&b, "t", seconds(r.Uptime))
	quotedField(&b, "state", r.State.String())
	field(&b, "target", r.Target.FormatTenths())
	field(&b, "water", reading(r.Water))
	field(&b, "sake", reading(r.Sake))
	if r.Aiming {
		field(&b, "water_target", r.WaterSetpoint.FormatTenths())
	}
	field(&b, "duty", strconv.FormatInt(int64(r.Duty), decimal))
	field(&b, "on", gate(r.On))
	if r.Stop != safety.None {
		quotedField(&b, "stop", r.Stop.String())
	}
	return b.String()
}

// level 止めた理由 stop から行の重大度を決める
func level(stop safety.Reason) string {
	if stop != safety.None {
		return levelWarn
	}
	return levelInfo
}

// field b に空白 1 つと key=v を足す（v はクォートの要らない値）
func field(b *strings.Builder, key, v string) {
	b.WriteByte(' ')
	b.WriteString(key)
	b.WriteByte('=')
	b.WriteString(v)
}

// quotedField b に空白 1 つと key=v を足す（v が空か、mustQuote の文字か制御文字を含むなら " で囲む）
//
// 囲んだ中の " と \ と制御文字は Go の文字列リテラルの書き方（\n・\r・\t、ほかは \u00XX）でエスケープし、1 行に収める
func quotedField(b *strings.Builder, key, v string) {
	if v != "" && !needsQuote(v) {
		field(b, key, v)
		return
	}
	field(b, key, `"`)
	for i := range len(v) {
		switch c := v[i]; c {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < ' ' {
				b.WriteString(unicodeEscape)
				b.WriteByte(hexDigits[c>>nibbleBits])
				b.WriteByte(hexDigits[c&nibbleMask])
				continue
			}
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
}

// needsQuote v が mustQuote の文字か制御文字（空白より小さいバイト）を含むか（どれも ASCII なのでバイトで見る）
func needsQuote(v string) bool {
	for i := range len(v) {
		if c := v[i]; c < ' ' || strings.IndexByte(mustQuote, c) >= 0 {
			return true
		}
	}
	return false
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

// gate ゲートの状態を gateOn か gateOff にする
func gate(on bool) string {
	if on {
		return gateOn
	}
	return gateOff
}
