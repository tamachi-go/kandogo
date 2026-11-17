// Button 決定ボタンを押したら pressed、離したら押していた時間と押した回数をシリアルに出す
//
// 長押しの判定に使う時間が実機で測れるかの確認用
package main

import (
	"machine"
	"strconv"
	"time"

	"github.com/tamachi-go/kandogo/internal/debounce"
)

const (
	// buttonPin 決定ボタン（もう一方は GND、内蔵プルアップで読むので押すと Low）
	buttonPin = machine.D10
	// pollInterval ボタンを読む間隔
	//
	// 確認用なので 1ms ポーリング（cmd/encoder と同じ）
	pollInterval = time.Millisecond
	// settleTime 押した・離したと確定するまで入力が変わらずに続く時間
	//
	// タクトスイッチのチャタリングは数 ms 程度なので余裕を見ている
	settleTime = 20 * time.Millisecond
	// decimal 数値を文字列にするときの基数
	decimal = 10
)

func main() {
	buttonPin.Configure(machine.PinConfig{Mode: machine.PinInputPullup})

	// 起動時に押されていても離した状態から始め、押した回数と時間に数える
	filter := debounce.New(settleTime, false, time.Now())
	presses := 0
	var pressedAt time.Time
	println("start")
	for {
		if change, ok := filter.Update(time.Now(), isPressed()); ok {
			if change.Active {
				presses++
				pressedAt = change.Since
				println("pressed count:", presses)
			} else {
				println("released held="+formatMilliseconds(change.Since.Sub(pressedAt)), "count:", presses)
			}
		}
		time.Sleep(pollInterval)
	}
}

func isPressed() bool {
	return !buttonPin.Get()
}

// formatMilliseconds d をミリ秒の整数にして単位付きで返す（例: "1234ms"）
func formatMilliseconds(d time.Duration) string {
	return strconv.FormatInt(d.Milliseconds(), decimal) + "ms"
}
