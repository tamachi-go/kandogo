package beep

import (
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// tagged 見分けられるよう On の長さを ms 単位で変えた 1 回だけのパターンを返す
func tagged(ms int) Pattern {
	return Pattern{{On: time.Duration(ms) * time.Millisecond}}
}

// equalPatterns a と b が同じパターンを同じ順に持つか返す
func equalPatterns(a, b []Pattern) bool {
	return slices.EqualFunc(a, b, slices.Equal[Pattern])
}

// newFilledPlayer 待ちに waiting を並べた size の Player を返す
func newFilledPlayer(t *testing.T, size int, waiting []Pattern) Player {
	t.Helper()

	p := NewPlayer(size)
	for _, w := range waiting {
		if !p.Enqueue(w) {
			t.Fatalf("Enqueue(%v) = false while filling, want true", w)
		}
	}
	return p
}

// drain 待ちに残っているパターンを先頭から順に取り出す（Run を動かしていないときだけ使う）
func drain(p Player) []Pattern {
	var got []Pattern
	for len(p.queue) > 0 {
		got = append(got, <-p.queue)
	}
	return got
}

func TestPlayerEnqueue(t *testing.T) {
	t.Parallel()

	first, second, next := tagged(1), tagged(2), tagged(3)
	tests := []struct {
		name    string
		size    int
		waiting []Pattern
		want    bool
		wantQ   []Pattern
	}{
		{name: "empty", size: 1, waiting: nil, want: true, wantQ: []Pattern{next}},
		{name: "full drops new one", size: 1, waiting: []Pattern{first}, want: false, wantQ: []Pattern{first}},
		{name: "room after waiting", size: 2, waiting: []Pattern{first}, want: true, wantQ: []Pattern{first, next}},
		{name: "full of two", size: 2, waiting: []Pattern{first, second}, want: false, wantQ: []Pattern{first, second}},
		{name: "size zero holds one", size: 0, waiting: nil, want: true, wantQ: []Pattern{next}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := newFilledPlayer(t, tt.size, tt.waiting)
			if got := p.Enqueue(next); got != tt.want {
				t.Errorf("Enqueue() = %v, want %v", got, tt.want)
			}
			if got := drain(p); !equalPatterns(got, tt.wantQ) {
				t.Errorf("queue = %v, want %v", got, tt.wantQ)
			}
		})
	}
}

func TestPlayerInterrupt(t *testing.T) {
	t.Parallel()

	first, second, alarm := tagged(1), tagged(2), tagged(3)
	tests := []struct {
		name        string
		size        int
		waiting     []Pattern
		wantDropped int
		wantQ       []Pattern
	}{
		{name: "empty", size: 1, waiting: nil, wantDropped: 0, wantQ: []Pattern{alarm}},
		{name: "replaces waiting", size: 1, waiting: []Pattern{first}, wantDropped: 1, wantQ: []Pattern{alarm}},
		{name: "room keeps waiting", size: 2, waiting: []Pattern{first}, wantDropped: 0, wantQ: []Pattern{first, alarm}},
		{
			name: "drops only the oldest", size: 2, waiting: []Pattern{first, second},
			wantDropped: 1, wantQ: []Pattern{second, alarm},
		},
		{name: "size zero replaces", size: 0, waiting: []Pattern{first}, wantDropped: 1, wantQ: []Pattern{alarm}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := newFilledPlayer(t, tt.size, tt.waiting)
			if got := p.Interrupt(alarm); got != tt.wantDropped {
				t.Errorf("Interrupt() dropped = %d, want %d", got, tt.wantDropped)
			}
			if got := drain(p); !equalPatterns(got, tt.wantQ) {
				t.Errorf("queue = %v, want %v", got, tt.wantQ)
			}
		})
	}
}

func TestPlayerRun(t *testing.T) {
	t.Parallel()

	first, second := tagged(1), tagged(2)
	tests := []struct {
		name    string
		waiting []Pattern
	}{
		{name: "nothing", waiting: nil},
		{name: "in order", waiting: []Pattern{first, second}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := newFilledPlayer(t, len(tt.waiting), tt.waiting)
			close(p.queue)
			var got recorder
			p.Run(&got, got.sleep)

			var want recorder
			for _, w := range tt.waiting {
				Play(w, &want, want.sleep)
			}
			if !slices.Equal(got.events, want.events) {
				t.Errorf("Run() events = %v, want %v", got.events, want.events)
			}
		})
	}
}

// TestPlayerInterruptWhileRunning Run と並行して Interrupt しても戻り、最後に鳴るのが割り込んだ音になるか（-race で確かめる）
//
// Run が 2 つの select の間に割り込んで送り直しになる道は、窓が狭くてこのテストではほぼ通らない
// その道は TestPlayerInterruptRequeues で確かめる
func TestPlayerInterruptWhileRunning(t *testing.T) {
	t.Parallel()

	const rounds = 100
	click, alarm := tagged(1), tagged(2)
	p := NewPlayer(1)
	var r recorder
	done := make(chan struct{})
	go func() {
		p.Run(&r, r.sleep)
		close(done)
	}()
	for range rounds {
		p.Enqueue(click)
		p.Interrupt(alarm)
	}
	close(p.queue)
	<-done

	var last recorder
	Play(alarm, &last, last.sleep)
	if len(r.events) < len(last.events) {
		t.Fatalf("Run() events = %v, want to end with %v", r.events, last.events)
	}
	if got := r.events[len(r.events)-len(last.events):]; !slices.Equal(got, last.events) {
		t.Errorf("Run() last events = %v, want %v", got, last.events)
	}
}

// TestPlayerInterruptRequeues Interrupt が待ちをいっぱいと見てから捨てるまでの間に取り出されて空いても、割り込んだ音を必ず並べるか
//
// Interrupt の 2 つの select の間には止まるところがないので、偽の時計のバブルやフェイクで動く順を決めても、その間に取り出させることはできない
// 代わりに、取り出す側が休まず待ちを見続けて、並べた音をすぐ取り出す競争を何度も起こす
// 送り直しがないと、その道に入った回で割り込んだ音が並ばずに届かない
// 正しければどの回でも届くので、揺れて落ちることはない
func TestPlayerInterruptRequeues(t *testing.T) {
	t.Parallel()
	// 取り出す側が休まず回るので、並んで動かせないと競争が起きないうえ、ほかを長く待たせる
	if runtime.GOMAXPROCS(0) < 2 {
		t.Skip("needs GOMAXPROCS >= 2 to race Interrupt against the receiver")
	}

	// lostAfter 割り込んだ音が取り出されないまま、これだけ待ったら届かなかったとみなす（-race と並列のテストで遅れても届く長さ）
	const lostAfter = 5 * time.Second
	click, alarm := tagged(1), tagged(2)
	tests := []struct {
		name string
		// rounds 待ちを埋めてから割り込む回数（送り直しを消すと、たいてい数十回のうちに届かない回が出る）
		rounds int
	}{
		{name: "receiver races the drop", rounds: 10000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := NewPlayer(1)
			// 1 回に届く割り込みの音は 1 つなので、1 つ持てれば受け取る側を待たせない
			alarms := make(chan struct{}, 1)
			var stopped atomic.Bool
			defer stopped.Store(true)
			go takeEagerly(p, alarm, alarms, &stopped)
			for i := range tt.rounds {
				p.Enqueue(click)
				p.Interrupt(alarm)
				select {
				case <-alarms:
				case <-time.After(lostAfter):
					t.Fatalf("round %d: interrupted pattern never reached the receiver", i)
				}
			}
		})
	}
}

// takeEagerly stopped になるまで休まず p の待ちを見て取り出し、alarm を取り出すたびに alarms に送る
//
// 待ちが空でも眠らないので、並べた音を Interrupt の 2 つの select の間に取り出すことがある
func takeEagerly(p Player, alarm Pattern, alarms chan<- struct{}, stopped *atomic.Bool) {
	for {
		select {
		case got := <-p.queue:
			if got[0] == alarm[0] {
				alarms <- struct{}{}
			}
		default:
			if stopped.Load() {
				return
			}
		}
	}
}
