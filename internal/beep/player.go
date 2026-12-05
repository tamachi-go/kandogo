package beep

import "time"

// Player 鳴らす順番待ちを持ち、Run を動かしている goroutine に順に鳴らしてもらう
//
// Play は鳴り終わるまでブロックするので、呼び出し側（メインループ）は Enqueue・Interrupt で並べるだけにして待たない
// 順番待ちは送る側と受け取る側の両方が持つ（Interrupt が待っている音を押しのけるため）
type Player struct {
	queue chan Pattern
}

// NewPlayer 鳴らしている途中に size 個まで待たせておける Player を返す
//
// size が 1 未満なら 1 にする（待ちがないと Interrupt が待ちを空けられず戻らないため）
func NewPlayer(size int) Player {
	return Player{queue: make(chan Pattern, max(size, 1))}
}

// Run 待ちに並んだパターンを並んだ順に sounder で鳴らし続ける（専用の goroutine で呼ぶ）
//
// 待つのは sleep で行う（Play と同じ）
func (p Player) Run(sounder Sounder, sleep func(time.Duration)) {
	for pattern := range p.queue {
		Play(pattern, sounder, sleep)
	}
}

// Enqueue pattern を待ちの最後に並べ、並べられたかを返す
//
// 待ちがいっぱいなら pattern を捨てて false を返す（呼び出し側を待たせない）
func (p Player) Enqueue(pattern Pattern) bool {
	select {
	case p.queue <- pattern:
		return true
	default:
		return false
	}
}

// Interrupt pattern を必ず待ちに並べ、そのために捨てた待ちの数を返す
//
// 待ちがいっぱいなら先頭から 1 つずつ捨てて空きを作る（鳴らしている途中の音は止めない）
// 捨てようとした間に Run が取り出して空いたときは、捨てずに並べ直す
func (p Player) Interrupt(pattern Pattern) (dropped int) {
	for {
		select {
		case p.queue <- pattern:
			return dropped
		default:
		}
		select {
		case <-p.queue:
			dropped++
		default:
		}
	}
}
