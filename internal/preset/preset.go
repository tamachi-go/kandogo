// Package preset 燗のプリセット（名前と目標の酒温）
package preset

import "github.com/tamachi-go/kandogo/internal/temperature"

// 各プリセットの目標の酒温
const (
	hinatakanTarget = 30 * temperature.Degree
	hitohadaTarget  = 35 * temperature.Degree
	nurukanTarget   = 40 * temperature.Degree
	jokanTarget     = 45 * temperature.Degree
	atsukanTarget   = 50 * temperature.Degree
	tobikiriTarget  = 55 * temperature.Degree
)

// Preset 燗の種類 1 つ分
type Preset struct {
	// Name 画面に出す名前（OLED のフォントに合わせて英大文字のみ）
	Name string
	// Target 目標の酒温
	Target temperature.MilliCelsius
}

// All プリセットを目標の酒温が低い順に返す
//
// グローバル変数を避けるため呼ぶたびに新しいスライスを作る
func All() []Preset {
	return []Preset{
		{Name: "HINATAKAN", Target: hinatakanTarget},
		{Name: "HITOHADA", Target: hitohadaTarget},
		{Name: "NURUKAN", Target: nurukanTarget},
		{Name: "JOKAN", Target: jokanTarget},
		{Name: "ATSUKAN", Target: atsukanTarget},
		{Name: "TOBIKIRI", Target: tobikiriTarget},
	}
}
