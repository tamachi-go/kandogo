// Package beep ブザーの鳴らし方（鳴らす時間と休む時間の並び）を表して、その通りに鳴らす（Player で順番待ちに並べて別の goroutine で鳴らすこともできる）
package beep

import (
	"slices"
	"time"
)

// Tone 1回分の鳴らす時間と、そのあと休む時間
type Tone struct {
	On  time.Duration
	Off time.Duration
}

// Pattern 先頭から順に鳴らす Tone の並び
type Pattern []Tone

// Sounder 音を出す・止めるができる出力（圧電ブザーなど）
type Sounder interface {
	Start()
	Stop()
}

// Repeat tone を count 回続けたパターンを返す
//
// count が 0 以下なら空を返す
func Repeat(tone Tone, count int) Pattern {
	if count <= 0 {
		return nil
	}
	return slices.Repeat(Pattern{tone}, count)
}

// Play p の通りに sounder を鳴らし、終わるまで待つ
//
// 待つのは sleep で行う（テストで時間を進めずに確かめるため）
// 終わったときは必ず止まっている
func Play(p Pattern, sounder Sounder, sleep func(time.Duration)) {
	for _, tone := range p {
		sounder.Start()
		sleep(tone.On)
		sounder.Stop()
		sleep(tone.Off)
	}
}
