package main

import (
	"time"

	"github.com/tamachi-go/kandogo/internal/beep"
	"github.com/tamachi-go/kandogo/internal/board"
	"github.com/tamachi-go/kandogo/internal/chime"
)

// soundQueueSize 鳴らしている途中に待たせておけるパターンの数（あふれた分は鳴らさない）
const soundQueueSize = 1

// soundPlayer メインループを止めずにブザーを鳴らす（notify.Sounds）
//
// beep.Play は鳴り終わるまでブロックするので、専用の goroutine（beep.Player.Run）に鳴らしてもらう
type soundPlayer struct {
	player  beep.Player
	click   beep.Pattern
	reached beep.Pattern
	alarm   beep.Pattern
	warning beep.Pattern
}

// startSoundPlayer b を鳴らす goroutine を起動して soundPlayer を返す
func startSoundPlayer(b board.Buzzer) soundPlayer {
	player := beep.NewPlayer(soundQueueSize)
	go player.Run(b, time.Sleep)
	return soundPlayer{
		player:  player,
		click:   chime.Click(),
		reached: chime.Reached(),
		alarm:   chime.Alarm(),
		warning: chime.Warning(),
	}
}

// Alarm 異常で止めたことを知らせる音を鳴らす
//
// 知らせ損ねないよう、待ちが埋まっていたら待っている音を捨てて差し替える（鳴らしている途中の音は鳴り終わってから鳴る）
func (s soundPlayer) Alarm() {
	for range s.player.Interrupt(s.alarm) {
		println("sound dropped: replaced by alarm")
	}
}

// Warning 保温の残り時間が少ないことを知らせる音を鳴らす
func (s soundPlayer) Warning() {
	s.play(s.warning)
}

// Click 決定・中止・確認・延長の操作音を鳴らす
func (s soundPlayer) Click() {
	s.play(s.click)
}

// Reached 目標到達の音を鳴らす
func (s soundPlayer) Reached() {
	s.play(s.reached)
}

// play p を鳴らす順番に並べる（待ちがいっぱいなら捨てて、メインループを待たせない）
func (s soundPlayer) play(p beep.Pattern) {
	if !s.player.Enqueue(p) {
		println("sound dropped: still playing")
	}
}
