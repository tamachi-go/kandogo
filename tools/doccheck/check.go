package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 規約に合わない 1 か所
type issue struct {
	file string
	line int
	msg  string
}

// 数字と ℃ の間の空白（全角の空白も含む）
var spaceBeforeCelsius = regexp.MustCompile(`[0-9][ \t\x{3000}]+℃`)

// 「//go:build」や「//export」のような、文ではなくツールに向けたコメント
var directive = regexp.MustCompile(`^//([a-z0-9]+:[a-z0-9]|line |export |extern )`)

type checker struct {
	fset   *token.FileSet
	file   string
	issues []issue
}

// 1 ファイルを確かめる
//
// dirName は package main の doc に書くコマンド名を決めるのに使う
func checkSource(filename, dirName string, src []byte) ([]issue, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	if ast.IsGenerated(f) {
		return nil, nil
	}

	c := &checker{fset: fset, file: filename}
	c.checkPackageDoc(f, dirName)
	for _, decl := range f.Decls {
		c.checkDecl(decl)
	}
	for _, cg := range f.Comments {
		for _, cm := range cg.List {
			c.checkLines(cm)
		}
	}
	slices.SortStableFunc(c.issues, func(a, b issue) int { return cmp.Compare(a.line, b.line) })

	return c.issues, nil
}

func (c *checker) reportf(line int, format string, args ...any) {
	c.issues = append(c.issues, issue{file: c.file, line: line, msg: fmt.Sprintf(format, args...)})
}

// go doc と pkg.go.dev の表示に合わせ、package の doc だけは名前から始める
//
// package main はコマンド名を先頭大文字にした形（Blink など）、それ以外は「Package foo」にする
func (c *checker) checkPackageDoc(f *ast.File, dirName string) {
	line, text, ok := c.firstDocLine(f.Doc)
	if !ok {
		return
	}
	name := "Package " + f.Name.Name
	if f.Name.Name == "main" {
		r, size := utf8.DecodeRuneInString(dirName)
		name = string(unicode.ToUpper(r)) + dirName[size:]
	}
	rest, ok := cutName(text, name)
	if !ok {
		c.reportf(line, "doc comment should start with the name %q", name)

		return
	}
	if msg := descriptionProblem(rest); msg != "" {
		c.reportf(line, "%s", msg)
	}
}

// 関数の中の宣言は doc ではないので、ファイル直下の宣言だけを見る
func (c *checker) checkDecl(decl ast.Decl) {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		c.checkDoc(d.Doc, []string{d.Name.Name})
		c.checkFields(d.Type) // 引数・戻り値・型パラメータの匿名の構造体とインターフェース
	case *ast.GenDecl:
		if d.Tok == token.IMPORT {
			return
		}
		var all []string
		for _, spec := range d.Specs {
			all = append(all, specNames(spec)...)
		}
		c.checkDoc(d.Doc, all)
		for _, spec := range d.Specs {
			c.checkSpec(spec)
		}
	}
}

func (c *checker) checkSpec(spec ast.Spec) {
	switch s := spec.(type) {
	case *ast.TypeSpec:
		c.checkDoc(s.Doc, specNames(s))
		c.checkFields(s.Type)
	case *ast.ValueSpec:
		c.checkDoc(s.Doc, specNames(s))
		if s.Type != nil {
			c.checkFields(s.Type)
		}
		// 型推論の var v = struct{ ... }{} は初期化式の中に型がある
		for _, v := range s.Values {
			c.checkFields(v)
		}
	}
}

// 構造体のフィールドとインターフェースのメソッドの doc を見る（入れ子の構造体も）
//
// 関数リテラルの本体の中の宣言は doc ではないので、シグネチャだけを見る
func (c *checker) checkFields(node ast.Node) {
	ast.Inspect(node, func(n ast.Node) bool {
		var list *ast.FieldList
		switch t := n.(type) {
		case *ast.FuncLit:
			c.checkFields(t.Type)

			return false
		case *ast.StructType:
			list = t.Fields
		case *ast.InterfaceType:
			list = t.Methods
		}
		if list != nil {
			for _, field := range list.List {
				c.checkDoc(field.Doc, fieldNames(field))
			}
		}

		return true
	})
}

// 宣言する名前（names のどれか）で始まる doc コメントを見つける
func (c *checker) checkDoc(cg *ast.CommentGroup, names []string) {
	line, text, ok := c.firstDocLine(cg)
	if !ok {
		return
	}
	for _, name := range names {
		if _, ok := cutName(text, name); ok {
			c.reportf(line, "doc comment should not start with the name %q", name)
		}
	}
}

// doc コメントのうち、ディレクティブと空行を除いた最初の行
func (c *checker) firstDocLine(cg *ast.CommentGroup) (int, string, bool) {
	if cg == nil {
		return 0, "", false
	}
	for _, cm := range cg.List {
		if directive.MatchString(cm.Text) {
			continue
		}
		start := c.fset.Position(cm.Pos()).Line
		for i, l := range commentLines(cm) {
			if t := strings.TrimSpace(l); t != "" {
				return start + i, t, true
			}
		}
	}

	return 0, "", false
}

// text が name で始まっていれば、その後ろを返す
//
// 名前のすぐあとに英数字が続くもの（Foo に対する Foobar）は別の語として扱う
func cutName(text, name string) (string, bool) {
	rest, ok := strings.CutPrefix(text, name)
	if !ok {
		return "", false
	}
	if r, _ := utf8.DecodeRuneInString(rest); isIdentRune(r) {
		return "", false
	}

	return rest, true
}

// Go の識別子に使う ASCII の文字（日本語の説明は識別子の続きとみなさない）
func isIdentRune(r rune) bool {
	return r < utf8.RuneSelf && (r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r))
}

// package の doc の名前の後ろ（rest）が「空白 1 つ + 説明」になっていなければ、その理由を返す
func descriptionProblem(rest string) string {
	if rest == "" {
		return "doc comment should continue with one space and a description after the name"
	}
	desc, ok := strings.CutPrefix(rest, " ")
	if !ok {
		r, _ := utf8.DecodeRuneInString(rest)

		return fmt.Sprintf("doc comment should put one space after the name, not %q", r)
	}
	if r, _ := utf8.DecodeRuneInString(desc); desc == "" || unicode.IsSpace(r) {
		return "doc comment should put exactly one space after the name"
	}
	// 「Package foo は温度を読む」「Package foo、温度を読む」「Package foo: 温度を読む」のような書き方を見つける
	// 説明がこれらの文字で始まる言葉（「もし」など）だと誤検知になるが、doc の書き出しではまず使わない
	particles := []string{
		"から", "まで", "より",
		"は", "が", "の", "を", "に", "で", "と", "も", "へ", "や",
		"、", "，", ",", "：", ":", "。", ".",
	}
	for _, p := range particles {
		if strings.HasPrefix(desc, p) {
			return fmt.Sprintf("doc comment should not put %q after the name", p)
		}
	}

	return ""
}

// すべてのコメントの各行で、句点と行末の「.」と数字と ℃ の間の空白を見る
//
// `。` `．` は行末か途中かを問わず使わない（1 行 1 文にする）
// インラインコードの中は記号として書いたものなので見ない
func (c *checker) checkLines(cm *ast.Comment) {
	if directive.MatchString(cm.Text) {
		return
	}
	// 行末の「.」でも文末の句点ではないもの
	allowedDotSuffixes := []string{"...", "e.g.", "i.e."}
	start := c.fset.Position(cm.Pos()).Line
	for i, l := range commentLines(cm) {
		if m := period.FindString(stripInlineCode(l)); m != "" {
			c.reportf(start+i, "do not use %q in comments; write one sentence per line (write the symbol as inline code)", m)
		}
		// 「(stop.)」のように、ピリオドのあとに閉じ括弧が続くものも見る
		t := strings.TrimRightFunc(l, func(r rune) bool { return unicode.IsSpace(r) || isClosingBracket(r) })
		if strings.HasSuffix(t, ".") && !hasAnySuffix(t, allowedDotSuffixes) {
			c.reportf(start+i, "comment line should not end with %q", ".")
		}
		if spaceBeforeCelsius.MatchString(l) {
			c.reportf(start+i, "no space between a number and ℃ (write 50℃)")
		}
	}
}

// コメントの記号（// や /* */）を除いた各行
func commentLines(cm *ast.Comment) []string {
	if text, ok := strings.CutPrefix(cm.Text, "//"); ok {
		return []string{text}
	}
	text := strings.TrimSuffix(strings.TrimPrefix(cm.Text, "/*"), "*/")

	return strings.Split(text, "\n")
}

// ピリオドのあとに来うる閉じ括弧・閉じ引用符
func isClosingBracket(r rune) bool {
	return strings.ContainsRune(")]}）」』】〕〉》］｝\"'”’", r)
}

func hasAnySuffix(s string, suffixes []string) bool {
	return slices.ContainsFunc(suffixes, func(suffix string) bool { return strings.HasSuffix(s, suffix) })
}

// 宣言する名前（_ は doc の書き出しにならないので除く）
func specNames(spec ast.Spec) []string {
	switch s := spec.(type) {
	case *ast.TypeSpec:
		return []string{s.Name.Name}
	case *ast.ValueSpec:
		return identNames(s.Names)
	}

	return nil
}

// フィールドの名前（埋め込みは型の名前）
func fieldNames(field *ast.Field) []string {
	if len(field.Names) > 0 {
		return identNames(field.Names)
	}
	if name := typeName(field.Type); name != "" {
		return []string{name}
	}

	return nil
}

func identNames(ids []*ast.Ident) []string {
	var names []string
	for _, id := range ids {
		if id.Name != "_" {
			names = append(names, id.Name)
		}
	}

	return names
}

func typeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.StarExpr:
		return typeName(t.X)
	case *ast.IndexExpr:
		return typeName(t.X)
	case *ast.IndexListExpr:
		return typeName(t.X)
	}

	return ""
}
