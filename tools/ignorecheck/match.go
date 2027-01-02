package main

import (
	"fmt"
	"regexp/syntax"
	"slices"
	"unicode"
)

const (
	// リポジトリ直下からのパスの形（空の要素がない）
	validPath = `^[^/]+(/[^/]+)*$`
	// 名前が拡張子だけの .md
	//
	// ci.yml の .+ は 1 文字以上、paths-ignore の * は 0 文字以上なので判定が違うが、使わない名前なので比べない
	exemptPath = `(^|/)\.md$`
)

// 正規表現を 1 文字ずつ進めて判定する
//
// regexp.Regexp では文字列を 1 つずつしか試せないので、途中の状態を比べられるよう自前で進める
type matcher struct {
	prog *syntax.Prog
}

// 途中まで読んだときの状態
type state struct {
	// 次に実行する命令の番号（昇順）
	pcs []int
	// 読んだところまでで一致が決まった
	matched bool
}

// expr を grep -E と同じ POSIX の拡張正規表現として読む
//
// \d などの GNU grep と意味が違い得る書き方は、ここでエラーになる
func newMatcher(expr string) (*matcher, error) {
	re, err := syntax.Parse(expr, syntax.POSIX)
	if err != nil {
		return nil, fmt.Errorf("parse regexp: %w", err)
	}
	prog, err := syntax.Compile(re.Simplify())
	if err != nil {
		return nil, fmt.Errorf("compile regexp: %w", err)
	}

	return &matcher{prog: prog}, nil
}

func (m *matcher) start() state {
	return state{pcs: []int{m.prog.Start}}
}

// s から文字を読まずに進める命令をたどり、文字を読む命令の番号と、一致したかを返す
func (m *matcher) follow(s state, flags syntax.EmptyOp) ([]int, bool) {
	if s.matched {
		return nil, true
	}
	var runes []int
	seen := make(map[int]bool)
	for stack := slices.Clone(s.pcs); len(stack) > 0; {
		pc := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[pc] {
			continue
		}
		seen[pc] = true
		inst := &m.prog.Inst[pc]
		if inst.Op == syntax.InstMatch {
			return nil, true
		}
		if len(inst.Rune) > 0 {
			runes = append(runes, pc)
		}
		stack = append(stack, skip(inst, flags)...)
	}

	return runes, false
}

// inst のあと、文字を読まずに実行する命令の番号
func skip(inst *syntax.Inst, flags syntax.EmptyOp) []int {
	switch inst.Op {
	case syntax.InstAlt, syntax.InstAltMatch:
		return []int{int(inst.Out), int(inst.Arg)}
	case syntax.InstEmptyWidth:
		if inst.Arg&uint32(flags) != inst.Arg {
			return nil
		}

		return []int{int(inst.Out)}
	case syntax.InstCapture, syntax.InstNop:
		return []int{int(inst.Out)}
	case syntax.InstFail, syntax.InstMatch,
		syntax.InstRune, syntax.InstRune1, syntax.InstRuneAny, syntax.InstRuneAnyNotNL:
	}

	return nil
}

// prev は直前の文字（先頭なら -1）
func (m *matcher) step(s state, prev, r rune) state {
	runes, matched := m.follow(s, syntax.EmptyOpContext(prev, r))
	if matched {
		return state{matched: true}
	}
	// grep は行のどこから始まる一致も探すので、次の文字からの一致も始める
	next := m.start()
	for _, pc := range runes {
		if inst := &m.prog.Inst[pc]; inst.MatchRune(r) {
			next.pcs = append(next.pcs, int(inst.Out))
		}
	}
	slices.Sort(next.pcs)
	next.pcs = slices.Compact(next.pcs)

	return next
}

// prev までで文字列が終わるときに一致するか
func (m *matcher) accepts(s state, prev rune) bool {
	_, matched := m.follow(s, syntax.EmptyOpContext(prev, -1))

	return matched
}

// 代表の文字の候補
//
// ASCII にない文字も区別できるよう、正規表現の中の文字の範囲の両端とその隣も入れる
func candidates(ms []*matcher) []rune {
	// 例が読みやすくなるよう、英小文字から選ぶ
	var runes []rune
	for r := 'a'; r <= 'z'; r++ {
		runes = append(runes, r)
	}
	for r := '!'; r <= '~'; r++ {
		runes = append(runes, r)
	}
	runes = append(runes, ' ')
	for _, m := range ms {
		for _, inst := range m.prog.Inst {
			for _, r := range inst.Rune {
				runes = append(runes, r-1, r, r+1)
			}
		}
	}

	return slices.DeleteFunc(runes, func(r rune) bool { return !unicode.IsPrint(r) })
}

// どの正規表現でも区別されない文字をまとめ、それぞれの代表を返す
func alphabet(ms []*matcher) []rune {
	var reps []rune
	seen := make(map[string]bool)
	for _, r := range candidates(ms) {
		var matches []bool
		for _, m := range ms {
			for i := range m.prog.Inst {
				matches = append(matches, m.prog.Inst[i].MatchRune(r))
			}
		}
		if key := fmt.Sprint(matches); !seen[key] {
			seen[key] = true
			reps = append(reps, r)
		}
	}

	return reps
}

// path まで読んだときの、それぞれの正規表現の状態
type node struct {
	path   []rune
	states []state
}

// 直前の文字（先頭なら -1）
func (n node) prev() rune {
	if len(n.path) == 0 {
		return -1
	}

	return n.path[len(n.path)-1]
}

func (n node) step(ms []*matcher, r rune) node {
	next := node{path: append(slices.Clone(n.path), r)}
	for i, m := range ms {
		next.states = append(next.states, m.step(n.states[i], n.prev(), r))
	}

	return next
}

func (n node) accepts(ms []*matcher) []bool {
	got := make([]bool, len(ms))
	for i, m := range ms {
		got[i] = m.accepts(n.states[i], n.prev())
	}

	return got
}

// a に一致して b に一致しないパスのうち、最も短いものの 1 つ
//
// 読み進めた状態の組をすべてたどるので、見つからなければそのようなパスはない
// POSIX の書き方に \b はなく、先頭のあとの進み方は直前の文字で変わらないので、たどったかは状態だけで見分ける
func findOnly(a, b string) (string, bool, error) {
	var ms []*matcher
	for _, expr := range []string{a, b, validPath, exemptPath} {
		m, err := newMatcher(expr)
		if err != nil {
			return "", false, err
		}
		ms = append(ms, m)
	}
	want := []bool{true, false, true, false}
	runes := alphabet(ms)

	var first node
	for _, m := range ms {
		first.states = append(first.states, m.start())
	}
	seen := make(map[string]bool)
	for queue := []node{first}; len(queue) > 0; queue = queue[1:] {
		if slices.Equal(queue[0].accepts(ms), want) {
			return string(queue[0].path), true, nil
		}
		for _, r := range runes {
			next := queue[0].step(ms, r)
			if key := fmt.Sprint(next.states); !seen[key] {
				seen[key] = true
				queue = append(queue, next)
			}
		}
	}

	return "", false, nil
}
