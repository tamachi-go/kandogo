// Package notify 操作画面の Action（ui.Action）のうち、ブザーの音と LED の点灯で知らせるものを出力に割り当てる
//
// ヒーターはここでは扱わない（状態と safety の判定から毎ループ決める）
package notify

import "github.com/tamachi-go/kandogo/internal/ui"

// Sounds 知らせる音を鳴らす出力（呼び出し側を待たせずに鳴らすこと）
type Sounds interface {
	// Alarm 異常で止めたことを知らせる音を鳴らす
	Alarm()
	// Reached 目標到達の音を鳴らす
	Reached()
	// Warning 保温の残り時間が少ないことを知らせる音を鳴らす
	Warning()
	// Click 決定・中止・確認・延長の操作音を鳴らす
	Click()
}

// Light 到達を知らせる LED
type Light interface {
	// On 点ける
	On()
	// Off 消す
	Off()
}

// Perform action を sounds と light に割り当てて鳴らし・点ける（extended は保温を延ばせたか）
//
// 音を先に、LED を後に出す
// 音も LED も 1 回の呼び出しで多くて 1 つずつ
func Perform(action ui.Action, extended bool, sounds Sounds, light Light) {
	// 待ちに入れられる音は 1 つだけなので、同じループで重なったら知らせる意味の大きいものを鳴らす
	// 決定と到達が同じループで来る（決定した時点で酒温が目標以上）ときは到達音、止めたときは異常音
	switch {
	case action.Has(ui.PlayAlarm):
		sounds.Alarm()
	case action.Has(ui.PlayReached):
		sounds.Reached()
	case action.Has(ui.PlayWarning):
		sounds.Warning()
	case action.Has(ui.StartHeating), action.Has(ui.StopHeating), action.Has(ui.ClearFault), extended:
		sounds.Click()
	}
	// 点灯と消灯が同時に来ることはないが、来たら消灯を優先する
	switch {
	case action.Has(ui.LightOff):
		light.Off()
	case action.Has(ui.LightOn):
		light.On()
	}
}
