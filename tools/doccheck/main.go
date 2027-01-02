// Doccheck docs/conventions.md のコメントと文章の書き方の規約のうち、機械的に見られるものを確かめる
//
// golangci-lint の godot は文末に「.」を求める逆の規約なので無効にしてあり、代わりにこれで見る
//   - doc コメントを、宣言する識別子の名前から書き始めない
//   - package の doc だけは「Package foo」（package main はコマンド名）と空白 1 つで始め、助詞や「、」「:」を挟まずに説明を続ける
//   - コメントに `。` `．` を使わない（行末も途中も）、行末に「.」を付けない
//   - 数字と ℃ の間に空白を入れない
//
// Markdown は、`。` を使わず文の終わりを改行にしているかと、段落の中の改行が <br> かを見る
// 対象の Markdown は README.md・CONTRIBUTING.md・CLAUDE.md・docs/・.claude/skills の SKILL.md など
//
// 使い方: doccheck [ディレクトリ ...]（省略時はカレントディレクトリ）
// 違反を「ファイル:行: 内容」で出し、あれば終了コード 1 で終わる
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// 違反が見つかった（内容は出力済み）
var errViolations = errors.New("comment convention violations found")

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		if !errors.Is(err, errViolations) {
			fmt.Fprintln(os.Stderr, "doccheck:", err)
		}
		os.Exit(1)
	}
}

func run(dirs []string, out io.Writer) error {
	if len(dirs) == 0 {
		dirs = []string{"."}
	}
	var issues []issue
	for _, dir := range dirs {
		found, err := checkDir(dir)
		if err != nil {
			return err
		}
		issues = append(issues, found...)
	}
	for _, is := range issues {
		if _, err := fmt.Fprintf(out, "%s:%d: %s\n", is.file, is.line, is.msg); err != nil {
			return fmt.Errorf("write result: %w", err)
		}
	}
	if len(issues) > 0 {
		return errViolations
	}

	return nil
}

// dir 以下の .go と .md のファイルをすべて確かめる
func checkDir(dir string) ([]issue, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", dir, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", dir, err)
	}
	defer func() { _ = root.Close() }() // 読むだけなので閉じるときのエラーは結果に関わらない

	fsys := root.FS()
	names, err := sourceFiles(fsys)
	if err != nil {
		return nil, fmt.Errorf("walk %s: %w", dir, err)
	}
	var issues []issue
	for _, name := range names {
		src, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		filename := filepath.Join(dir, filepath.FromSlash(name))
		if strings.HasSuffix(name, ".md") {
			issues = append(issues, checkMarkdown(filename, src)...)

			continue
		}
		pkgDir := filepath.Base(filepath.Join(absDir, filepath.FromSlash(path.Dir(name))))
		found, err := checkSource(filename, pkgDir, src)
		if err != nil {
			return nil, err
		}
		issues = append(issues, found...)
	}

	return issues, nil
}

// 隠しディレクトリのうち、中の SKILL.md だけを見るディレクトリ
const skillsDir = ".claude/skills"

// fsys の中の .go と .md のファイル
//
// 隠しディレクトリ・build・testdata・vendor・node_modules は見ない
// ただし .claude/skills の下の SKILL.md は docs と同じ文章なので見る（.claude のほかのものは見ない）
// fsys は os.Root から作るので、外を指すシンボリックリンクはたどらない
func sourceFiles(fsys fs.FS) ([]string, error) {
	var names []string
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && name != "." && skipDir(name, d.Name()):
			return fs.SkipDir
		case !d.IsDir() && isTarget(name):
			names = append(names, name)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk: %w", err)
	}

	return names, nil
}

// name は fsys の中のパス、base はその最後の要素
func skipDir(name, base string) bool {
	switch {
	case name == ".claude" || name == skillsDir:
		return false
	case strings.HasPrefix(name, ".claude/") && !strings.HasPrefix(name, skillsDir+"/"):
		return true
	}
	switch base {
	case "build", "testdata", "vendor", "node_modules":
		return true
	}

	return strings.HasPrefix(base, ".")
}

func isTarget(name string) bool {
	if strings.HasPrefix(name, ".claude/") {
		return strings.HasPrefix(name, skillsDir+"/") && path.Base(name) == "SKILL.md"
	}

	return strings.HasSuffix(name, ".go") || strings.HasSuffix(name, ".md")
}
