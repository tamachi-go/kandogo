package main

import (
	"fmt"
	"regexp"
	"strings"
)

// sentenceEnd 文末の句点（閉じ括弧の手前も）のあとに、行末・表のセルの区切り・<br> が来るもの
var sentenceEnd = regexp.MustCompile("([。．])[)\\]}）」』】〕〉》］｝\"'”’]*[ \\t]*(\\||<br>|$)")

// checkMarkdown Markdown の文末が「。」で終わっていないかを見る（文の終わりは改行にする規約）
//
// コードブロック（``` や ~~~ で囲んだ部分）の中は見ない
func checkMarkdown(filename string, src []byte) []issue {
	var (
		issues []issue
		fence  string // 開いているコードブロックの記号（``` など）。空ならコードブロックの外
	)
	for i, line := range strings.Split(string(src), "\n") {
		if marker, ok := fenceMarker(line); ok {
			switch {
			case fence == "":
				fence = marker
			case strings.HasPrefix(marker, fence) && strings.TrimSpace(line) == marker:
				fence = ""
			}

			continue
		}
		if fence != "" {
			continue
		}
		if m := sentenceEnd.FindStringSubmatch(line); m != nil {
			issues = append(issues, issue{
				file: filename,
				line: i + 1,
				msg:  fmt.Sprintf("sentence should end with a line break, not %q", m[1]),
			})
		}
	}

	return issues
}

// minFence コードブロックの囲みになる ` か ~ の最少の数
const minFence = 3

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
