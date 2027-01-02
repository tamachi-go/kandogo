// Package chime 本体（cmd/kandogo）が操作や状態の変化をブザーで知らせる音の鳴らし方
//
// 確認用の cmd/buzzer も本体の音を確かめるために同じものを鳴らすので、ここで 1 か所に決める
// 呼ぶたびに新しい beep.Pattern を返すので、起動時に 1 回だけ呼んで持っておく
package chime

import (
	"time"

	"github.com/tamachi-go/kandogo/internal/beep"
)

// 長さ・間・回数は、実機で鳴らして聞き取りやすいものを選んだ
const (
	// 操作音と到達音の 1 回の長さと間
	shortBeep = 100 * time.Millisecond
	shortGap  = 100 * time.Millisecond
	// 到達音を鳴らす回数
	reachedCount = 3
	// 異常で止めたときに鳴らす長さ
	alarmBeep = time.Second
	// 保温の残りが少ないときの音の 1 回の長さと間と回数
	warningBeep  = 300 * time.Millisecond
	warningGap   = 200 * time.Millisecond
	warningCount = 2
)

// 決定・中止・確認・延長の操作音
func Click() beep.Pattern {
	return beep.Pattern{{On: shortBeep}}
}

// 目標到達の音
func Reached() beep.Pattern {
	return beep.Repeat(beep.Tone{On: shortBeep, Off: shortGap}, reachedCount)
}

// 異常で止めたことを知らせる音
func Alarm() beep.Pattern {
	return beep.Pattern{{On: alarmBeep}}
}

// 保温の残り時間が少ないことを知らせる音
func Warning() beep.Pattern {
	return beep.Repeat(beep.Tone{On: warningBeep, Off: warningGap}, warningCount)
}
