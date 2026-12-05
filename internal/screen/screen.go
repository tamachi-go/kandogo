// Package screen 操作画面の状態と温度から、OLED に出す行の文字列を組み立てる
//
// 描画は呼び出し側が行うので、machine に依存せずホストでテストできる
// OLED（Width×Height）に proggy TinySZ8pt7b を 1 文字 CharAdvance×LineHeight ピクセルで出す前提で、英大文字・数字・記号だけを使う
package screen

import (
	"strconv"
	"strings"
	"time"

	"github.com/tamachi-go/kandogo/internal/preset"
	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/ui"
)

const (
	// Width OLED の幅（ピクセル）
	Width = 128
	// Height OLED の高さ（ピクセル）
	Height = 64
	// CharAdvance 1 文字ごとに進める幅（ピクセル）
	//
	// フォントの XAdvance（6）のままだと字間が 1 ピクセルしかなく詰まって見えるので、1 ピクセル広げる
	CharAdvance = 7
	// LineHeight 行の間隔（ピクセル、フォントの YAdvance）
	LineHeight = 10
	// Columns 1 行に収まる文字数
	Columns = Width / CharAdvance
	// Rows 画面に収まる行数
	Rows = Height / LineHeight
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
	// extendHint 保温を延ばせるとき、短押しで延長・長押しで中止を 1 行で知らせる
	extendHint = "TAP:MORE HOLD:STOP"
	// warmWaterNotice 加熱を始めたときに湯が目標より熱かった（湯をうめてもらう）
	warmWaterNotice = "WATER TOO WARM"
	// leftLabel 保温を止めるまでの残り時間・目標に届くまでの残り時間の見込みの名前
	leftLabel = "LEFT"
	// aboutMark 見込みの残り時間の前に付ける（見積もりなので「約」の意味）
	aboutMark = "~"
	// minuteUnit 見込みの残り時間の単位（分）
	minuteUnit = " MIN"
	// unknownLeft 見込みの残り時間を見積もれないときに出す
	unknownLeft = "--"
	// warningMark 残り時間が少ないときに残り時間の後ろに付ける
	warningMark = " !"

	stoppedTitle = "STOPPED"
	confirmHint  = "PRESS BTN TO OK"

	secondsPerMinute = int(time.Minute / time.Second)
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
	// Presets 一覧に並べるプリセット（ui.Machine.Presets）
	// Machine の中身をそのまま指すので書き換えない
	Presets []preset.Preset
	// Selected 選んでいる（加熱中・保温中は決定した）プリセットの Presets での位置（ui.Machine.SelectedIndex）
	//
	// 0 以上 len(Presets) 未満であること（範囲外だと加熱中・保温中の表示で panic する）
	Selected int
	Sake     Reading
	Water    Reading
	// Elapsed 目標に到達してからの時間（保温中だけ使う）
	Elapsed time.Duration
	// HeatingElapsed 加熱を始めてからの時間（加熱中だけ使う）
	HeatingElapsed time.Duration
	// HeatingLeft / HeatingLeftKnown 目標に届くまでの残り時間の見込みと、見積もれたか（eta.Estimator.Left、加熱中だけ使う）
	//
	// HeatingLeft は分単位であること（秒は出さない）
	HeatingLeft      time.Duration
	HeatingLeftKnown bool
	// HoldingLeft / HoldingWarning / CanExtend safety.Status の保温の残り時間・警告・延長できるか（保温中だけ使う）
	//
	// HoldingLeft が 0 のときは残り時間の行を出さない
	HoldingLeft    time.Duration
	HoldingWarning bool
	CanExtend      bool
	// WarmWater 加熱を始めたときに湯が目標より熱かった（ui.Machine.WarmWater、加熱中だけ使う）
	WarmWater bool
	// Fault 止めた原因（停止中だけ使う）
	Fault ui.Fault
}

// NewView 操作画面 m・safety の判定 st・時刻 now から View を組み立てる
//
// heatingLeft / heatingLeftKnown には目標に届くまでの残り時間の見込み（eta.Estimator.Left）を渡す
func NewView(m *ui.Machine, st safety.Status, heatingLeft time.Duration, heatingLeftKnown bool, now time.Time) View {
	return View{
		State:            m.State(),
		Presets:          m.Presets(),
		Selected:         m.SelectedIndex(),
		Sake:             Reading(st.Sake),
		Water:            Reading(st.Water),
		Elapsed:          now.Sub(m.ReachedAt()),
		HeatingElapsed:   now.Sub(m.HeatingAt()),
		HeatingLeft:      heatingLeft,
		HeatingLeftKnown: heatingLeftKnown,
		HoldingLeft:      st.HoldingLeft,
		HoldingWarning:   st.HoldingWarning,
		CanExtend:        st.CanExtend,
		WarmWater:        m.WarmWater(),
		Fault:            m.Fault(),
	}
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
	case ui.Stopped:
		return stopped(v)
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

// heating 加熱を始めてからの経過時間、決めたプリセットと目標、酒温・水温、目標に届くまでの残り時間の見込み
//
// 湯が熱すぎるときは見込みの代わりにそれを知らせる（湯をうめないと酒温が目標を超えるので、見込みより大事なため）
func heating(v View) Lines {
	notice := heatingLeftLine(v.HeatingLeft, v.HeatingLeftKnown)
	if v.WarmWater {
		notice = warmWaterNotice
	}
	return Lines{
		padRight(heatingTitle, nameWidth) + clock(v.HeatingElapsed),
		presetLine(v.Presets[v.Selected]),
		sakeLine(v.Sake),
		waterLine(v.Water),
		notice,
		stopHint,
	}
}

// holding 到達からの経過時間、決めたプリセットと目標、酒温・水温、保温を止めるまでの残り時間
func holding(v View) Lines {
	hint := stopHint
	if v.CanExtend {
		hint = extendHint
	}
	return Lines{
		padRight(keepTitle, nameWidth) + clock(v.Elapsed),
		presetLine(v.Presets[v.Selected]),
		sakeLine(v.Sake),
		waterLine(v.Water),
		leftLine(v.HoldingLeft, v.HoldingWarning),
		hint,
	}
}

// stopped 止めた原因と確かめ方、酒温・水温
func stopped(v View) Lines {
	cause, hint := faultText(v.Fault)
	return Lines{
		stoppedTitle,
		cause,
		hint,
		sakeLine(v.Sake),
		waterLine(v.Water),
		confirmHint,
	}
}

// faultText 止めた原因 f の短い説明と、利用者に確かめてほしいことを返す
func faultText(f ui.Fault) (cause, hint string) {
	if f.Watchdog {
		return "WATCHDOG RESET", "HEATER WAS STOPPED"
	}
	switch f.Reason {
	case safety.WaterSensorFault:
		return "WATER SENSOR ERR", "CHECK WATER PROBE"
	case safety.SakeSensorFault:
		return "SAKE SENSOR ERR", "CHECK SAKE PROBE"
	case safety.WaterTooHot:
		return "WATER TOO HOT", "LET IT COOL DOWN"
	case safety.RisingTooFast:
		return "DRY HEAT?", "CHECK WATER LEVEL"
	case safety.NotRising:
		return "NOT HEATING", "CHECK HEATER"
	case safety.HeatingTimeout:
		return "TIMEOUT", "HEATING TOO LONG"
	case safety.HoldingTimeout:
		return "HOLD TIMEOUT", "CHECK WATER LEVEL"
	case safety.None:
	}
	return "UNKNOWN ERROR", ""
}

// heatingLeftLine 目標に届くまでの残り時間の見込みを "LEFT  ~18 MIN" の形で、見積もれないときは "LEFT  --" で返す
func heatingLeftLine(left time.Duration, known bool) string {
	label := padRight(leftLabel, labelWidth)
	if !known {
		return label + unknownLeft
	}
	return label + aboutMark + strconv.Itoa(int(left/time.Minute)) + minuteUnit
}

// leftLine 保温を止めるまでの残り時間を "LEFT  119:59" の形で返す（warning なら後ろに印を付ける）
//
// left が 0 以下なら空にする（到達したループでは safety がまだ保温の判定をしておらず、LEFT 00:00 と誤って見えるため）
func leftLine(left time.Duration, warning bool) string {
	if left <= 0 {
		return ""
	}
	line := padRight(leftLabel, labelWidth) + clock(left)
	if warning {
		line += warningMark
	}
	return line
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
