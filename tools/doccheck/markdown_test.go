package main

import (
	"fmt"
	"slices"
	"testing"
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
				"文の終わりは改行\n\n" +
				"- 途中の句点。は見ない\n" +
				"  - 句点のない閉じ括弧は許す（止める）\n\n" +
				"| a | b |\n| - | - |\n| 1 | 一つ目<br>二つ目 |\n",
		},
		{
			name: "sentence ends",
			src: "文末の句点。\n" +
				"全角のピリオド．\n" +
				"- 閉じ括弧の前の句点（止める。）\n" +
				"- 閉じ括弧の前の句点（「止める。」）  \n" +
				"| 表のセルの終わり。 | b |\n" +
				"| 改行の前。<br>次の文 |\n",
			want: []string{
				"1: sentence should end with a line break, not \"。\"",
				"2: sentence should end with a line break, not \"．\"",
				"3: sentence should end with a line break, not \"。\"",
				"4: sentence should end with a line break, not \"。\"",
				"5: sentence should end with a line break, not \"。\"",
				"6: sentence should end with a line break, not \"。\"",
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
				"コードブロックのあと。\n" +
				"インラインコードの中 `句点。`\n",
			want: []string{
				"10: sentence should end with a line break, not \"。\"",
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
