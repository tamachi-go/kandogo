package main

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// lineKind Markdown の行の種類（段落の中の改行を見分けるのに使う）
type lineKind int

const (
	kindBlank     lineKind = iota // 空行
	kindText                      // 文の行（段落や箇条書きの続き）
	kindListStart                 // 箇条書きの開始
	kindBlock                     // それ以外のブロック（見出し・表・HTML・区切り線・リンクの参照の定義・@ の行・引用・コードブロックの囲み）
)

// minFence コードブロックの囲みになる ` か ~ の最少の数
const minFence = 3

// hardBreakSpaces Markdown の強制改行になる行末の空白の数
const hardBreakSpaces = 2

var (
	// period 文の終わりの句点（インラインコードの中は記号として書いたものなので、取り除いてから見る）
	period = regexp.MustCompile(`[。．]`)
	// htmlComment 1 行の HTML コメント
	htmlComment = regexp.MustCompile(`<!--.*?-->`)
	// lineBreakTag 行末の <br>（<br/> や <br /> も、大文字小文字を問わず）
	lineBreakTag = regexp.MustCompile(`(?i)<br\s*/?>$`)
	// blockStart 段落を続けない行（見出し・表・HTML・区切り線と見出しの下線・リンクの参照の定義・CLAUDE.md のインポート・引用）
	blockStart = regexp.MustCompile(`^(` + strings.Join([]string{
		`\s{0,3}#{1,6}(\s|$)`, // 見出し
		`\s*\|`,               // 表
		`\s*<[A-Za-z!/]`,      // HTML
		`\s{0,3}(=+|-+|(\*\s*){3,}|(_\s*){3,}|(-\s*){3,})\s*$`, // 区切り線と見出しの下線
		`\s{0,3}\[[^\]]+\]:\s`,                                 // リンクの参照の定義
		`\s*@`,                                                 // CLAUDE.md のインポート
		`\s*>`,                                                 // 引用
	}, "|") + `)`)
	// listStart 箇条書きの開始
	listStart = regexp.MustCompile(`^\s*([-*+]|[0-9]+[.)])(\s|$)`)
)

// checkMarkdown Markdown の文章の書き方を見る
//
// コードブロック（``` や ~~~ で囲んだ部分）の中は見ない
//   - 「。」「．」を使わず、文の終わりは改行にする（記号そのものはインラインコードで書く）
//   - 段落や箇条書きの中で行を分けるときは、表示でも改行されるよう前の行の末尾を <br> にする
func checkMarkdown(filename string, src []byte) []issue {
	var (
		issues []issue
		fence  string // 開いているコードブロックの記号（``` など）、空ならコードブロックの外
		prev   = kindBlank
		prevLn string
	)
	report := func(line int, format string, args ...any) {
		issues = append(issues, issue{file: filename, line: line, msg: fmt.Sprintf(format, args...)})
	}
	for i, line := range strings.Split(string(src), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if codeLine(&fence, line) {
			prev = kindBlock

			continue
		}
		text := htmlComment.ReplaceAllString(stripInlineCode(line), "")
		if m := period.FindString(text); m != "" {
			report(i+1, "do not use %q; end the sentence with a line break (write the symbol as inline code)", m)
		}
		kind := classify(line)
		if kind == kindText && (prev == kindText || prev == kindListStart) {
			if msg := lineBreakProblem(prevLn); msg != "" {
				report(i, "%s", msg)
			}
		}
		prev, prevLn = kind, line
	}
	// 段落の中の改行は次の行を読んでから前の行に出すので、行の順に並べ直す
	slices.SortStableFunc(issues, func(a, b issue) int { return cmp.Compare(a.line, b.line) })

	return issues
}

func classify(line string) lineKind {
	switch {
	case strings.TrimSpace(line) == "":
		return kindBlank
	case listStart.MatchString(line):
		return kindListStart
	case blockStart.MatchString(line):
		return kindBlock
	}

	return kindText
}

// lineBreakProblem 段落の中で次の行に続く行が <br> で終わっていなければ、その理由を返す
func lineBreakProblem(line string) string {
	t := strings.TrimRight(line, " \t")
	switch {
	case lineBreakTag.MatchString(t):
		return ""
	case strings.HasSuffix(t, `\`):
		return `use <br> instead of a trailing "\" for a line break`
	case len(line)-len(t) >= hardBreakSpaces:
		return "use <br> instead of trailing spaces for a line break"
	}

	return "line inside a paragraph should end with <br> (or separate paragraphs with a blank line)"
}

// stripInlineCode インラインコード（同じ数の ` で囲んだ部分）を取り除く
func stripInlineCode(line string) string {
	var b strings.Builder
	for {
		start := strings.Index(line, "`")
		if start == -1 {
			b.WriteString(line)

			return b.String()
		}
		n := len(line[start:]) - len(strings.TrimLeft(line[start:], "`"))
		end := closingTicks(line[start+n:], n)
		if end == -1 {
			// 閉じない ` は文字として残す
			b.WriteString(line[:start+n])
			line = line[start+n:]

			continue
		}
		b.WriteString(line[:start])
		line = line[start+n+end+n:]
	}
}

// closingTicks s の中で、ちょうど n 個並んだ ` の位置（なければ -1）
func closingTicks(s string, n int) int {
	for i := 0; i < len(s); {
		if s[i] != '`' {
			i++

			continue
		}
		j := i
		for j < len(s) && s[j] == '`' {
			j++
		}
		if j-i == n {
			return i
		}
		i = j
	}

	return -1
}

// codeLine 行がコードブロックの囲みか中なら true（fence に開いている囲みの記号を持つ）
func codeLine(fence *string, line string) bool {
	marker, ok := fenceMarker(line)
	switch {
	case !ok:
		return *fence != ""
	case *fence == "":
		*fence = marker
	case strings.HasPrefix(marker, *fence) && strings.TrimSpace(line) == marker:
		*fence = ""
	}

	return true
}

// fenceMarker 行がコードブロックの囲み（minFence 個以上の ` か ~）で始まっていれば、その記号を返す
func fenceMarker(line string) (string, bool) {
	t := strings.TrimLeft(line, " \t")
	for _, c := range []string{"`", "~"} {
		n := len(t) - len(strings.TrimLeft(t, c))
		if n >= minFence {
			return t[:n], true
		}
	}

	return "", false
}
