package main

import (
	"fmt"
	"slices"
	"testing"
)

// checkSourceTest checkSource のテーブル駆動テストの 1 ケース
type checkSourceTest struct {
	name string
	dir  string
	src  string
	want []string
}

func TestCheckSource(t *testing.T) {
	t.Parallel()

	runCheckSourceTests(t, []checkSourceTest{
		{
			name: "ok",
			src: `// Package p 温度を扱う
package p

// Foo 温度を読む
//
// 2 行目の Foo は説明の続きなので見ない
func Foo() {}

// Bar returns something
type Bar struct {
	// Value 温度（50℃ なら 50000）
	Value int
	// Baz 埋め込み
	Baz
}

// Baz 埋め込まれる型
type Baz interface {
	// Read 読む
	Read() int
}

// sakeLow / sakeHigh / sakeStep 酒温を sakeLow から sakeHigh まで sakeStep ずつ上げる
const (
	sakeLow  = 30
	sakeHigh = 55
	sakeStep = 1
)

// 見出しとしてのグループの doc
const (
	a = 1
	b = 2
)

// errX 見分けるための sentinel
var errX = error(nil)
`,
		},
		{
			name: "package doc",
			src: `// Package p は温度を扱う
package p
`,
			want: []string{"1: doc comment should not put \"は\" after the name"},
		},
		{
			name: "package doc without Package",
			src: `// p 温度を扱う
package p
`,
			want: []string{"1: doc comment should start with the name \"Package p\""},
		},
		{
			name: "package main uses the capitalized command name",
			dir:  "blink",
			src: `// Blink LED を点滅させる
package main
`,
		},
		{
			name: "package main with hyphenated command name",
			dir:  "tinygo-packages-driver",
			src: `// Tinygo-packages-driver GOPACKAGESDRIVER
package main
`,
		},
		{
			name: "package main with other name",
			dir:  "blink",
			src: `// Package main LED を点滅させる
package main
`,
			want: []string{"1: doc comment should start with the name \"Blink\""},
		},
		{
			name: "particles and separators after the name",
			src: `package p

// Foo は温度を読む
func Foo() {}

// Bar の値
type Bar int

// Baz、温度
const Baz = 1

// Qux: 温度
var Qux = 1

// Quux から読む
func Quux() {}
`,
			want: []string{
				"3: doc comment should not put \"は\" after the name",
				"6: doc comment should not put \"の\" after the name",
				"9: doc comment should put one space after the name, not '、'",
				"12: doc comment should put one space after the name, not ':'",
				"15: doc comment should not put \"から\" after the name",
			},
		},
		{
			name: "spacing after the name",
			src: `package p

// Fooの値
func Foo() {}

// Bar  温度
func Bar() {}

// Baz
func Baz() {}
`,
			want: []string{
				"3: doc comment should put one space after the name, not 'の'",
				"6: doc comment should put exactly one space after the name",
				"9: doc comment should continue with one space and a description after the name",
			},
		},
		{
			name: "doc that does not start with the name",
			src: `package p

// 温度を読む
func Foo() {}

// Foobar 別の語
func Foo2() {}

// T の名前で始まる
func (T) Method() {}
`,
			want: []string{
				"3: doc comment should start with the name \"Foo\"",
				"6: doc comment should start with the name \"Foo2\"",
				"9: doc comment should start with the name \"Method\"",
			},
		},
		{
			name: "struct fields, interface methods and specs in a group",
			src: `package p

type T struct {
	// Value は温度
	Value int
	// Inner 入れ子
	Inner struct {
		// x の値
		x int
	}
}

type I interface {
	// 読む
	Read() int
}

const (
	// a は 1
	a = 1
	// b / c は 2
	b, c = 2, 2
)
`,
			want: []string{
				"4: doc comment should not put \"は\" after the name",
				"8: doc comment should not put \"の\" after the name",
				"14: doc comment should start with the name \"Read\"",
				"19: doc comment should not put \"は\" after the name",
				"21: doc comment should not put \"は\" after the name",
			},
		},
		{
			name: "group doc that starts with a name is checked",
			src: `package p

// a / b は定数
const (
	a = 1
	b = 2
)
`,
			want: []string{"3: doc comment should not put \"は\" after the name"},
		},
		{
			name: "local declarations and blank names are not docs",
			src: `package p

func f() {
	// 説明用の一時的な値。
	const x = 1
	tests := []struct {
		// 期待する値
		want int
	}{}
	_, _ = x, tests
}

// 型が満たすことを確かめる
var _ = 1
`,
			want: []string{"4: do not use \"。\" in comments; write one sentence per line (write the symbol as inline code)"},
		},
		{
			name: "trailing periods",
			src: `package p

// Foo 温度を読む
//
// 2 行目も見る.
// 省略記号は許す...
// 例は許す e.g.
func Foo() {
	x := 1 // 行末のコメントも見る.
	/* ブロックも見る
	   2 行目.
	*/
	_ = x
}

// Bar 閉じ括弧の前も見る (stop.)
// 閉じ括弧の前の省略記号は許す (e.g.)
// 途中のピリオドは許す (e.g. 50℃)
func Bar() {}
`,
			want: []string{
				"5: comment line should not end with \".\"",
				"9: comment line should not end with \".\"",
				"11: comment line should not end with \".\"",
				"16: comment line should not end with \".\"",
			},
		},
		{
			name: "full-width periods anywhere",
			src: `package p

// Foo 温度を読む。
//
// 途中の句点。次の文
func Foo() {
	x := 1 // 行末のコメントも見る。
	/* ブロックも見る
	   2 行目。次の文
	*/
	_ = x
}

// Bar 全角のピリオドも見る．
// 閉じ括弧の前の句点も見る（「止める。」）
// 閉じ括弧の前の句点も見る（止める。）
// 括弧の中の途中の句点も見る（止める。次の文）
// 記号はインラインコードで書く（` + "`。`" + ` や ` + "``a`。`b``" + `）
// 閉じない ` + "`" + ` の後ろの句点。
// 句点のない閉じ括弧は許す（止める）
func Bar() {}
`,
			want: []string{
				"3: do not use \"。\" in comments; write one sentence per line (write the symbol as inline code)",
				"5: do not use \"。\" in comments; write one sentence per line (write the symbol as inline code)",
				"7: do not use \"。\" in comments; write one sentence per line (write the symbol as inline code)",
				"9: do not use \"。\" in comments; write one sentence per line (write the symbol as inline code)",
				"14: do not use \"．\" in comments; write one sentence per line (write the symbol as inline code)",
				"15: do not use \"。\" in comments; write one sentence per line (write the symbol as inline code)",
				"16: do not use \"。\" in comments; write one sentence per line (write the symbol as inline code)",
				"17: do not use \"。\" in comments; write one sentence per line (write the symbol as inline code)",
				"19: do not use \"。\" in comments; write one sentence per line (write the symbol as inline code)",
			},
		},
		{
			name: "space between a number and ℃",
			src: `package p

// Foo 50 ℃ まで上げる（55℃ は許す、1/16　℃ は全角の空白）
func Foo() {
	// 80 ℃ を超えたら止める
}
`,
			want: []string{
				"3: no space between a number and ℃ (write 50℃)",
				"5: no space between a number and ℃ (write 50℃)",
			},
		},
		{
			name: "directives",
			src: `//go:build !tinygo

// Package p 温度を扱う
package p

// Foo 温度を読む
//
//go:noinline
func Foo() {}

//go:noinline
func bar() {}
`,
		},
		{
			name: "generated files are skipped",
			src: `// Code generated by x; DO NOT EDIT.

package p

// Foo は温度を読む。
func Foo() {}
`,
		},
	})
}

// TestCheckSourceNestedTypes 関数のシグネチャや初期化式の中の匿名の型と、括弧付きの宣言のまとまり
func TestCheckSourceNestedTypes(t *testing.T) {
	t.Parallel()

	runCheckSourceTests(t, []checkSourceTest{
		{
			name: "anonymous types in function signatures",
			src: `package p

func Foo[T interface {
	// 読む
	Read() int
}](opts struct {
	// Value は温度
	Value int
}) (r interface {
	// Close の後始末
	Close()
}) {
	_ = struct {
		// 関数の本体の中は見ない
		x int
	}{}

	return nil
}
`,
			want: []string{
				"4: doc comment should start with the name \"Read\"",
				"7: doc comment should not put \"は\" after the name",
				"10: doc comment should not put \"の\" after the name",
			},
		},
		{
			name: "parenthesized single spec with several names is a group",
			src: `package p

// 温度の範囲
const (
	low, high = 30, 55
)

// low2 は下限
const (
	low2, high2 = 30, 55
)

// 下限
const (
	low3 = 30
)
`,
			want: []string{
				"8: doc comment should not put \"は\" after the name",
				"13: doc comment should start with the name \"low3\"",
			},
		},
		{
			name: "struct types in initializers",
			src: `package p

var v = struct {
	// Value は温度
	Value int
}{}

var w = []struct {
	// name の名前
	name string
}{}

var f = func() int {
	_ = struct {
		// 関数リテラルの本体の中は見ない
		x int
	}{}

	return 0
}
`,
			want: []string{
				"4: doc comment should not put \"は\" after the name",
				"9: doc comment should not put \"の\" after the name",
			},
		},
	})
}

func runCheckSourceTests(t *testing.T, tests []checkSourceTest) {
	t.Helper()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := tt.dir
			if dir == "" {
				dir = "p"
			}
			issues, err := checkSource("x.go", dir, []byte(tt.src))
			if err != nil {
				t.Fatalf("checkSource() error = %v", err)
			}
			got := make([]string, 0, len(issues))
			for _, is := range issues {
				got = append(got, fmt.Sprintf("%d: %s", is.line, is.msg))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("checkSource() =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestCheckSourceParseError(t *testing.T) {
	t.Parallel()

	if _, err := checkSource("x.go", "p", []byte("package p\nfunc (")); err == nil {
		t.Error("checkSource() error = nil, want a parse error")
	}
}
