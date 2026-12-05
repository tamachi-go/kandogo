package main

import (
	"fmt"
	"slices"
	"testing"
)

const (
	msgPeriod     = "do not use \"。\"; end the sentence with a line break (write the symbol as inline code)"
	msgNeedBreak  = "line inside a paragraph should end with <br> (or separate paragraphs with a blank line)"
	msgBackslash  = "use <br> instead of a trailing \"\\\" for a line break"
	msgSpaceBreak = "use <br> instead of trailing spaces for a line break"
)

func TestCheckMarkdown(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		src  string
		want []string
	}{
		{
			name: "ok",
			src: "# 見出し\n\n" +
				"文の終わりは改行<br>\n" +
				"同じ段落の次の文<BR/>\n" +
				"もう一つ<br />\n" +
				"最後の文\n\n" +
				"空行で段落を分ける\n\n" +
				"- 箇条書き<br>\n" +
				"  続きの行\n" +
				"  - 下の階層\n" +
				"- 記号は `。` や ``a`。`b`` のインラインコードで書く\n" +
				"- <!-- コメントの中の。 --> は見ない\n\n" +
				"| a | b |\n| - | - |\n| 1 | 一つ目<br>二つ目 |\n\n" +
				"見出しの上の文\n" +
				"---\n\n" +
				"@docs/a.md\n" +
				"@docs/b.md\n\n" +
				"> 引用の行\n" +
				"[ref]: https://example.com\n",
		},
		{
			name: "periods anywhere",
			src: "文末の句点。\n\n" +
				"全角のピリオド．\n\n" +
				"途中の句点。次の文\n\n" +
				"- 閉じ括弧の前（止める。）\n" +
				"- **強調の中の文末。**\n" +
				"- _斜体。_ と ~~取り消し。~~\n" +
				"| 表のセル。 | b |\n" +
				"| 改行の前。<br/>次の文 |\n" +
				"閉じない ` の後ろの句点。\n",
			want: []string{
				"1: " + msgPeriod,
				"3: do not use \"．\"; end the sentence with a line break (write the symbol as inline code)",
				"5: " + msgPeriod,
				"7: " + msgPeriod,
				"8: " + msgPeriod,
				"9: " + msgPeriod,
				"10: " + msgPeriod,
				"11: " + msgPeriod,
				"12: " + msgPeriod,
			},
		},
		{
			name: "line breaks inside a paragraph",
			src: "一つ目の文\n" +
				"二つ目の文\n\n" +
				"- 箇条書き\n" +
				"  続きの行\n\n" +
				"空白 2 つの強制改行  \n" +
				"次の行\n\n" +
				"バックスラッシュの強制改行\\\n" +
				"次の行\n",
			want: []string{
				"1: " + msgNeedBreak,
				"4: " + msgNeedBreak,
				"7: " + msgSpaceBreak,
				"10: " + msgBackslash,
			},
		},
		{
			name: "CRLF",
			src:  "一つ目の文<br>\r\n二つ目の文\r\n三つ目の文。\r\n",
			want: []string{
				"2: " + msgNeedBreak,
				"3: " + msgPeriod,
			},
		},
		{
			name: "code blocks are skipped",
			src: "```sh\n" +
				"echo 句点。\n" +
				"```\n" +
				"- 字下げしたコードブロック\n\n" +
				"  ~~~~text\n" +
				"  ~~~\n" +
				"  短い囲みでは閉じない。\n" +
				"  ~~~~\n" +
				"コードブロックのあと。\n",
			want: []string{
				"10: " + msgPeriod,
			},
		},
		{
			name: "front matter",
			src: "---\n" +
				"name: x\n" +
				"description: 句点も見る。次の文\n" +
				"argument-hint: \"[x]\"\n" +
				"---\n\n" +
				"本文\n" +
				"続きの行\n",
			want: []string{
				"3: " + msgPeriod,
				"7: " + msgNeedBreak,
			},
		},
		{
			name: "--- after the first line is not front matter",
			src: "前の文\n\n" +
				"---\n" +
				"一つ目の文\n" +
				"二つ目の文\n",
			want: []string{
				"4: " + msgNeedBreak,
			},
		},
		{
			name: "unclosed fence hides the rest",
			src: "前の文。\n" +
				"```\n" +
				"閉じない囲みの中。\n" +
				"次の行\n",
			want: []string{
				"1: " + msgPeriod,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			issues := checkMarkdown("x.md", []byte(tt.src))
			got := make([]string, 0, len(issues))
			for _, is := range issues {
				got = append(got, fmt.Sprintf("%d: %s", is.line, is.msg))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("checkMarkdown() =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}
