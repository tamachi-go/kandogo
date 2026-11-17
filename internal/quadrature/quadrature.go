// Package quadrature 2 相（A/B）のロータリーエンコーダーの信号を回転のステップに変換する
//
// A/B をグレイコードの位相として扱い、隣の位相への遷移だけを数える
// 機械接点のチャタリングは行き来として打ち消し合い、2 ビット同時に変わった（飛んだ）遷移は向きが決まらないので無視する
// 回転の向きを逆にしたいときは A と B を入れ替えて渡す
package quadrature

// stepThreshold デテントに入ったときに 1 ステップと数える遷移数の下限
//
// 1 クリックは 4 遷移だが、無効遷移で 2 遷移を取りこぼしても数えられるよう半分にしている
const stepThreshold = 2

// Step 1 回の Update で進んだ向き
//
// 値は進んだクリック数（±1）
type Step int

const (
	// None ステップに満たない
	None Step = 0
	// Forward A が B より先に変わる向きに 1 ステップ進んだ
	Forward Step = 1
	// Backward B が A より先に変わる向きに 1 ステップ進んだ
	Backward Step = -1
)

// String 向きを人が読める形で返す
func (s Step) String() string {
	switch s {
	case Forward:
		return "forward"
	case Backward:
		return "backward"
	case None:
		return "none"
	default:
		return "unknown"
	}
}

// Phase A/B の状態を Forward の順に並べた位相
type Phase int

const (
	// PhaseALowBLow A・B とも Low
	PhaseALowBLow Phase = iota
	// PhaseAHighBLow A だけ High
	PhaseAHighBLow
	// PhaseAHighBHigh A・B とも High
	PhaseAHighBHigh
	// PhaseALowBHigh B だけ High
	PhaseALowBHigh
)

// phaseCount 位相の数
//
// Phase 型にすると列挙の一員として扱われるので int にしている
const phaseCount = int(PhaseALowBHigh) + 1

// PhaseOf A/B の読み取り値（High が true）から位相を返す
func PhaseOf(a, b bool) Phase {
	switch {
	case !a && !b:
		return PhaseALowBLow
	case a && !b:
		return PhaseAHighBLow
	case a && b:
		return PhaseAHighBHigh
	default:
		return PhaseALowBHigh
	}
}

// String A/B の状態を A・B の順に h（High）/ l（Low）で返す（例: "hl" は A が High で B が Low）
func (p Phase) String() string {
	switch p {
	case PhaseALowBLow:
		return "ll"
	case PhaseAHighBLow:
		return "hl"
	case PhaseAHighBHigh:
		return "hh"
	case PhaseALowBHigh:
		return "lh"
	default:
		return "unknown"
	}
}

// next Forward の向きに 1 つ進んだ位相を返す
func (p Phase) next() Phase {
	return Phase((int(p) + 1) % phaseCount)
}

// transition from から to への遷移で進んだ向き（+1 / -1）を返す（変化なしと無効な遷移は 0）
func transition(from, to Phase) int {
	switch {
	case to == from.next():
		return 1
	case from == to.next():
		return -1
	default:
		return 0
	}
}

// Decoder A/B の位相を順に受け取り、ステップに変換する
//
// デテント位相に入った時点で、前回のデテントから進んだ遷移数を見て判定する
// 判定点がデテントに固定されるので、無効遷移や半クリック位置での起動があっても次のデテントでずれが直る
type Decoder struct {
	detent Phase
	last   Phase
	// pending 前回のデテントから進んだ遷移数（向き付き）
	pending int
}

// NewDecoder デテント位置での位相 detent と現在の位相 current から Decoder を返す
func NewDecoder(detent, current Phase) *Decoder {
	return &Decoder{detent: detent, last: current}
}

// Update 現在の位相を受け取り、デテントに入って 1 ステップ進んでいたらその向きを、それ以外は None を返す
//
// 遷移を取りこぼさないよう、A/B が変わる間隔より短い周期で呼ぶこと
func (d *Decoder) Update(current Phase) Step {
	d.pending += transition(d.last, current)
	d.last = current
	if current != d.detent {
		return None
	}

	moved := d.pending
	d.pending = 0
	switch {
	case moved >= stepThreshold:
		return Forward
	case moved <= -stepThreshold:
		return Backward
	default:
		return None
	}
}
