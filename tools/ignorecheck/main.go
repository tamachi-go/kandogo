// Ignorecheck ci.yml の changes の ignore と、govulncheck.yml の paths-ignore が同じパスを省くかを確かめる
//
// 使い方: ignorecheck [リポジトリのディレクトリ]（省略時はカレントディレクトリ）
// 片方だけが省くパスの例を出し、あれば終了コード 1 で終わる
// 一覧を読み取れないときも終了コード 1 で終わる
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	ciFile   = ".github/workflows/ci.yml"
	vulnFile = ".github/workflows/govulncheck.yml"
)

// 片方だけが省くパスが見つかった（内容は出力済み）
var errMismatch = errors.New("ignore lists do not match")

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := run(dir, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "ignorecheck:", err)
		os.Exit(1)
	}
}

func run(dir string, out io.Writer) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	defer func() { _ = root.Close() }() // 読むだけなので閉じるときのエラーは結果に関わらない

	ciSrc, err := root.ReadFile(filepath.FromSlash(ciFile))
	if err != nil {
		return fmt.Errorf("read %s: %w", ciFile, err)
	}
	vulnSrc, err := root.ReadFile(filepath.FromSlash(vulnFile))
	if err != nil {
		return fmt.Errorf("read %s: %w", vulnFile, err)
	}
	expr, err := ignoreRegexp(string(ciSrc))
	if err != nil {
		return fmt.Errorf("%s: %w", ciFile, err)
	}
	globs, err := pathsIgnore(string(vulnSrc))
	if err != nil {
		return fmt.Errorf("%s: %w", vulnFile, err)
	}
	diffs, err := compare(expr, globs)
	if err != nil {
		return err
	}
	if len(diffs) == 0 {
		return nil
	}
	if _, err := fmt.Fprintln(out, strings.Join(diffs, "\n")); err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return errMismatch
}

// 片方だけが省くパスの例を、govulncheck.yml だけが省くものはパターンごとに、ci.yml だけが省くものは 1 つ返す
func compare(expr string, globs []string) ([]string, error) {
	if _, err := newMatcher(expr); err != nil {
		return nil, fmt.Errorf("%s: ignore: %w", ciFile, err)
	}
	globExprs := make([]string, 0, len(globs))
	var diffs []string
	for _, glob := range globs {
		globExpr, err := globRegexp(glob)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", vulnFile, err)
		}
		globExprs = append(globExprs, globExpr)
		example, found, err := findOnly(globExpr, expr)
		if err != nil {
			return nil, err
		}
		if found {
			diffs = append(diffs, fmt.Sprintf("%q is skipped only by %s (paths-ignore %q)", example, vulnFile, glob))
		}
	}
	example, found, err := findOnly(expr, strings.Join(globExprs, "|"))
	if err != nil {
		return nil, err
	}
	if found {
		diffs = append(diffs, fmt.Sprintf("%q is skipped only by %s (ignore)", example, ciFile))
	}

	return diffs, nil
}
