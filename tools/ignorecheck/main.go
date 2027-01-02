// Ignorecheck ci.yml の changes の ignore が、govulncheck.yml の paths-ignore から作った正規表現と同じかを確かめる
//
// 使い方: ignorecheck [リポジトリのディレクトリ]（省略時はカレントディレクトリ）
// 違うときは置き換える行を出し、一覧を読み取れないときと同じく終了コード 1 で終わる
package main

import (
	"fmt"
	"io/fs"
	"os"
)

const (
	ciFile   = ".github/workflows/ci.yml"
	vulnFile = ".github/workflows/govulncheck.yml"
)

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := run(os.DirFS(dir)); err != nil {
		fmt.Fprintln(os.Stderr, "ignorecheck:", err)
		os.Exit(1)
	}
}

func run(fsys fs.FS) error {
	ciSrc, err := fs.ReadFile(fsys, ciFile)
	if err != nil {
		return fmt.Errorf("read %s: %w", ciFile, err)
	}
	vulnSrc, err := fs.ReadFile(fsys, vulnFile)
	if err != nil {
		return fmt.Errorf("read %s: %w", vulnFile, err)
	}
	indent, got, err := ignoreRegexp(string(ciSrc))
	if err != nil {
		return fmt.Errorf("%s: %w", ciFile, err)
	}
	globs, err := pathsIgnore(string(vulnSrc))
	if err != nil {
		return fmt.Errorf("%s: %w", vulnFile, err)
	}
	want, err := globsRegexp(globs)
	if err != nil {
		return fmt.Errorf("%s: %w", vulnFile, err)
	}
	if got != want {
		return fmt.Errorf(`ignore in %s does not match paths-ignore in %s
If paths-ignore does not have your change yet, edit it first and run this again.
Once paths-ignore is right, replace the ignore line with:
%signore='%s'`, ciFile, vulnFile, indent, want)
	}

	return nil
}
