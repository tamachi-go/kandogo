package main

import (
	"fmt"
	"slices"
	"testing"
)

// checkSource のテーブル駆動テストの 1 ケース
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

// 温度を読む
//
// Foo を 2 行目から使うのは説明の続きなので見ない
func Foo() {}

// returns something
type Bar struct {
	// 温度（50℃ なら 50000）
	Value int
	// 埋め込み
	Baz
}

// 埋め込まれる型
type Baz interface {
	// 読む
	Read() int
}

// 酒温を sakeLow から sakeHigh まで sakeStep ずつ上げる
const (
	sakeLow  = 30
	sakeHigh = 55
	sakeStep = 1
)

// 見分けるための sentinel
var errX = error(nil)

// x を 2 倍にする（引数の名前で始めるのはよい）
func double(x int) int { return 2 * x }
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
			name: "package doc with a possessive particle after the name",
			src: `// Package p の温度
package p
`,
			want: []string{"1: doc comment should not put \"の\" after the name"},
		},
		{
			name: "package doc with a two-character particle after the name",
			src: `// Package p から温度を読む
package p
`,
			want: []string{"1: doc comment should not put \"から\" after the name"},
		},
		{
			name: "package doc with a separator after the name",
			src: `// Package p、温度を扱う
package p
`,
			want: []string{"1: doc comment should put one space after the name, not '、'"},
		},
		{
			name: "package doc with two spaces after the name",
			src: `// Package p  温度を扱う
package p
`,
			want: []string{"1: doc comment should put exactly one space after the name"},
		},
		{
			name: "package doc with only the name",
			src: `// Package p
package p
`,
			want: []string{"1: doc comment should continue with one space and a description after the name"},
		},
		{
			name: "package doc with a longer name",
			src: `// Package pq 温度を扱う
package p
`,
			want: []string{"1: doc comment should start with the name \"Package p\""},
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
	// Baz 埋め込み
	*q.Baz
	// b 2 つ目の名前
	a, b int
}

type I interface {
	// Read 読む
	Read() int
}

const (
	// a は 1
	a = 1
	// b / c は 2
	b, c = 2, 2
	// a ほかの宣言の名前
	d = 3
)
`,
			want: []string{
				"4: doc comment should not start with the name \"Value\"",
				"6: doc comment should not start with the name \"Inner\"",
				"8: doc comment should not start with the name \"x\"",
				"11: doc comment should not start with the name \"Baz\"",
				"13: doc comment should not start with the name \"b\"",
				"18: doc comment should not start with the name \"Read\"",
				"23: doc comment should not start with the name \"a\"",
				"25: doc comment should not start with the name \"b\"",
			},
		},
		{
			name: "local declarations and blank names are not docs",
			src: `package p

func f() {
	// x 説明用の一時的な値。
	const x = 1
	tests := []struct {
		// want 期待する値
		want int
	}{}
	_, _ = x, tests
}

// _ 型が満たすことを確かめる
var _ = 1
`,
			want: []string{"4: do not use \"。\" in comments; write one sentence per line (write the symbol as inline code)"},
		},
		{
			name: "trailing periods",
			src: `package p

// 温度を読む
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

// 閉じ括弧の前も見る (stop.)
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

// 温度を読む。
//
// 途中の句点。次の文
func Foo() {
	x := 1 // 行末のコメントも見る。
	/* ブロックも見る
	   2 行目。次の文
	*/
	_ = x
}

// 全角のピリオドも見る．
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

// 50 ℃ まで上げる（55℃ は許す、1/16　℃ は全角の空白）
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

// 温度を読む
//
//go:noinline
func Foo() {}

//go:noinline
func bar() {}

//go:noinline
// baz 温度を読む
func baz() {}
`,
			want: []string{"15: doc comment should not start with the name \"baz\""},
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

// 関数のシグネチャや初期化式の中の匿名の型と、括弧付きの宣言のまとまり
func TestCheckSourceNestedTypes(t *testing.T) {
	t.Parallel()

	runCheckSourceTests(t, []checkSourceTest{
		{
			name: "anonymous types in function signatures",
			src: `package p

func Foo[T interface {
	// Read 読む
	Read() int
}](opts struct {
	// Value は温度
	Value int
}) (r interface {
	// Close の後始末
	Close()
}) {
	_ = struct {
		// x 関数の本体の中は見ない
		x int
	}{}

	return nil
}
`,
			want: []string{
				"4: doc comment should not start with the name \"Read\"",
				"7: doc comment should not start with the name \"Value\"",
				"10: doc comment should not start with the name \"Close\"",
			},
		},
		{
			name: "group docs",
			src: `package p

// 温度の範囲
const (
	low  = 30
	high = 55
)

// low2 / high2 温度の範囲
const (
	low2  = 30
	high2 = 55
)

// high3 は上限
const (
	low3, high3 = 30, 55
)

// low4 は下限
const (
	low4 = 30
)

// T1 温度
type (
	T1 int
	// T2 水温
	T2 int
)

// high5 は上限
const (
	low5  = 30
	high5 = 55
)
`,
			want: []string{
				"9: doc comment should not start with the name \"low2\"",
				"15: doc comment should not start with the name \"high3\"",
				"20: doc comment should not start with the name \"low4\"",
				"25: doc comment should not start with the name \"T1\"",
				"28: doc comment should not start with the name \"T2\"",
				"32: doc comment should not start with the name \"high5\"",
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
		// x 関数リテラルの本体の中は見ない
		x int
	}{}

	return 0
}
`,
			want: []string{
				"4: doc comment should not start with the name \"Value\"",
				"9: doc comment should not start with the name \"name\"",
			},
		},
	})
}

// 名前のあとに続く文字で、宣言する名前（Foo）から書き始めたとみなすかが変わる境界
func TestCheckSourceNameBoundary(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		doc  string
		want bool
	}{
		{name: "only the name", doc: "// Foo", want: true},
		{name: "space", doc: "// Foo 温度を読む", want: true},
		{name: "full-width space", doc: "// Foo　温度を読む", want: true},
		{name: "space and particle", doc: "// Foo は温度を読む", want: true},
		{name: "particle", doc: "// Fooは温度を読む", want: true},
		{name: "other names", doc: "// Foo / Bar 温度を読む", want: true},
		{name: "punctuation", doc: "// Foo、温度を読む", want: true},
		{name: "colon", doc: "// Foo: 温度を読む", want: true},
		{name: "parenthesis", doc: "// Foo（温度を読む）", want: true},
		{name: "english", doc: "// Foo reads", want: true},
		{name: "no space after the slashes", doc: "//Foo 温度を読む", want: true},
		{name: "after an empty line", doc: "//\n// Foo 温度を読む", want: true},
		{name: "after a directive", doc: "//go:noinline\n// Foo 温度を読む", want: true},
		{name: "block", doc: "/*\nFoo 温度を読む\n*/", want: true},
		{name: "longer word", doc: "// Foobar 温度を読む"},
		{name: "digit", doc: "// Foo2 温度を読む"},
		{name: "underscore", doc: "// Foo_x 温度を読む"},
		{name: "shorter word", doc: "// Fo 温度を読む"},
		{name: "different case", doc: "// foo 温度を読む"},
		{name: "not at the beginning", doc: "// 温度を Foo で読む"},
		{name: "second line", doc: "// 温度を読む\n// Foo 温度を読む"},
		{name: "only a directive", doc: "//go:noinline"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			issues, err := checkSource("x.go", "p", []byte("package p\n\n"+tt.doc+"\nfunc Foo() {}\n"))
			if err != nil {
				t.Fatalf("checkSource() error = %v", err)
			}
			const msg = `doc comment should not start with the name "Foo"`
			got := slices.ContainsFunc(issues, func(is issue) bool { return is.msg == msg })
			if got != tt.want || len(issues) > 1 {
				t.Errorf("checkSource(%q) = %v, want the name reported: %v", tt.doc, issues, tt.want)
			}
		})
	}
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
