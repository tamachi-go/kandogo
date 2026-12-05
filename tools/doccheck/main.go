// Doccheck docs/conventions.md のコメントの規約のうち、機械的に見られるものを確かめる
//
// golangci-lint の godot は文末に「.」を求める逆の規約なので無効にしてあり、代わりにこれで見る
//   - doc コメントの最初の行は識別子名から書き始め、空白 1 つのあとに説明を続ける（助詞や「、」「:」を挟まない）
//   - コメントの行末に「。」や「.」を付けない
//   - 数字と ℃ の間に空白を入れない
//
// 使い方: doccheck [ディレクトリ ...]（省略時は .）。違反を「ファイル:行: 内容」で出し、あれば終了コード 1 で終わる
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

// errViolations 違反が見つかった（内容は出力済み）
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

// checkDir dir 以下の .go ファイルをすべて確かめる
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
	names, err := goFiles(fsys)
	if err != nil {
		return nil, fmt.Errorf("walk %s: %w", dir, err)
	}
	var issues []issue
	for _, name := range names {
		src, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		pkgDir := filepath.Base(filepath.Join(absDir, filepath.FromSlash(path.Dir(name))))
		found, err := checkSource(filepath.Join(dir, filepath.FromSlash(name)), pkgDir, src)
		if err != nil {
			return nil, err
		}
		issues = append(issues, found...)
	}

	return issues, nil
}

// goFiles fsys の中の .go ファイル
//
// 隠しディレクトリ・build・testdata・vendor・node_modules は見ない
// fsys は os.Root から作るので、外を指すシンボリックリンクはたどらない
func goFiles(fsys fs.FS) ([]string, error) {
	var names []string
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && name != "." && skipDir(d.Name()):
			return fs.SkipDir
		case !d.IsDir() && strings.HasSuffix(name, ".go"):
			names = append(names, name)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk: %w", err)
	}

	return names, nil
}

func skipDir(name string) bool {
	switch name {
	case "build", "testdata", "vendor", "node_modules":
		return true
	}

	return strings.HasPrefix(name, ".")
}
