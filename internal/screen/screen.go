// Package screen 操作画面の状態と温度から、OLED に出す行の文字列を組み立てる
//
// 描画は呼び出し側が行うので、machine に依存せずホストでテストできる
// OLED（128×64）に proggy TinySZ8pt7b を 1 文字 7×10 ピクセル（フォント本来の字送りより 1 ピクセル広げる）で出す前提で、英大文字・数字・記号だけを使う
package screen

import (
	"strconv"
	"strings"
	"time"

	"github.com/tamachi-go/kandogo/internal/preset"
	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/ui"
)

const (
	// Columns 1 行に収まる文字数（128 ピクセル ÷ 7 ピクセル）
	Columns = 18
	// Rows 画面に収まる行数（64 ピクセル ÷ 10 ピクセル）
	Rows = 6
)

const (
	// listRows 選択中にプリセットの一覧に使う行数（残りの行に温度を出す）
	listRows = 4
	// cursorAbove 一覧をずらすとき、カーソルの上に残すプリセットの数
	cursorAbove = 1

	cursor   = "> "
	noCursor = "  "
	// nameWidth プリセット名の欄の幅（最長の HINATAKAN と目標の間に 1 文字空ける）
	nameWidth = 10
	// labelWidth 温度の名前の欄の幅（WATER と値の間に 1 文字空ける）
	labelWidth = 6
	// unknownTemp 温度が読めないときに数値の代わりに出す
	unknownTemp = "--.-"
	celsius     = "C"

	heatingTitle = "HEATING"
	keepTitle    = "KEEP"
	stopHint     = "HOLD BTN TO STOP"

	secondsPerMinute = 60
	// clockDigits 経過時間の分・秒をゼロ埋めする桁数
	clockDigits = 2
)

// Reading 画面に出す温度 1 つ
type Reading struct {
	Temp temperature.MilliCelsius
	// Valid false なら Temp は使わず、読めなかったことを表示する
	Valid bool
}

// View 画面を組み立てるのに使う値
type View struct {
	State ui.State
	// Presets 一覧に並べるプリセット（ui.Machine と同じ preset.All() の並び）
	Presets []preset.Preset
	// Selected 選んでいる（加熱中・保温中は決定した）プリセットの Presets での位置（ui.Machine.SelectedIndex）
	//
	// 0 以上 len(Presets) 未満であること（範囲外だと加熱中・保温中の表示で panic する）
	Selected int
	Sake     Reading
	Water    Reading
	// Elapsed 目標に到達してからの時間（保温中だけ使う）
	Elapsed time.Duration
}

// Lines 画面の上から順に並べた行（空文字列の行は何も出さない）
//
// 配列なので == で前回の表示と比べられる
type Lines [Rows]string

// Render v の状態に合わせた画面の行を返す
//
// 知らない状態は選択中として出す
func Render(v View) Lines {
	switch v.State {
	case ui.Heating:
		return heating(v)
	case ui.Holding:
		return holding(v)
	case ui.Selecting:
	}
	return selecting(v)
}

// selecting プリセットの一覧（カーソル付き）と、今の酒温・水温
func selecting(v View) Lines {
	var lines Lines
	first := listStart(v.Selected, len(v.Presets))
	for row, p := range v.Presets[first:min(first+listRows, len(v.Presets))] {
		mark := noCursor
		if first+row == v.Selected {
			mark = cursor
		}
		lines[row] = mark + presetLine(p)
	}
	lines[listRows] = sakeLine(v.Sake)
	lines[listRows+1] = waterLine(v.Water)
	return lines
}

// heating 決めたプリセットと目標、酒温・水温
func heating(v View) Lines {
	return Lines{
		heatingTitle,
		presetLine(v.Presets[v.Selected]),
		sakeLine(v.Sake),
		waterLine(v.Water),
		"",
		stopHint,
	}
}

// holding 到達からの経過時間、決めたプリセットと目標、酒温・水温
func holding(v View) Lines {
	return Lines{
		padRight(keepTitle, nameWidth) + clock(v.Elapsed),
		presetLine(v.Presets[v.Selected]),
		sakeLine(v.Sake),
		waterLine(v.Water),
		"",
		stopHint,
	}
}

// listStart 選んでいる位置 selected が見えるよう、count 個のプリセットのうち一覧の先頭に出す位置を返す
func listStart(selected, count int) int {
	return max(min(selected-cursorAbove, count-listRows), 0)
}

// presetLine プリセット名と目標を "NURUKAN   40C" の形で返す
func presetLine(p preset.Preset) string {
	// プリセットの目標は整数の ℃ なので小数を出さない
	return padRight(p.Name, nameWidth) + strconv.Itoa(int(p.Target/temperature.Degree)) + celsius
}

func sakeLine(r Reading) string {
	return padRight("SAKE", labelWidth) + readingText(r)
}

func waterLine(r Reading) string {
	return padRight("WATER", labelWidth) + readingText(r)
}

// readingText 温度を "32.5C" の形で、読めないときは "--.-C" で返す
func readingText(r Reading) string {
	if !r.Valid {
		return unknownTemp + celsius
	}
	return r.Temp.FormatTenths() + celsius
}

// clock d を "mm:ss" の形で返す（負の値は 0、99 分を超えたら分の桁が増える）
func clock(d time.Duration) string {
	seconds := int(max(d, 0) / time.Second)
	return zeroPad(seconds/secondsPerMinute) + ":" + zeroPad(seconds%secondsPerMinute)
}

func zeroPad(n int) string {
	s := strconv.Itoa(n)
	return strings.Repeat("0", max(clockDigits-len(s), 0)) + s
}

// padRight s の右を空白で埋めて width 文字にする（長いときはそのまま）
func padRight(s string, width int) string {
	return s + strings.Repeat(" ", max(width-len(s), 0))
}
