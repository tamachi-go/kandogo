package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ci.yml の ignore='...' の行の字下げと中身
func ignoreRegexp(src string) (indent, expr string, err error) {
	found := regexp.MustCompile(`(?m)^( *)ignore='([^']*)'$`).FindAllStringSubmatch(src, -1)
	if len(found) != 1 {
		return "", "", fmt.Errorf("want exactly one line of ignore='...', found %d", len(found))
	}

	return found[0][1], found[0][2], nil
}

// govulncheck.yml の on.pull_request.paths-ignore のパターン
//
// YAML のライブラリを依存に足さないよう、字下げが 2 文字ずつで、引用符で囲んだ 1 行 1 パターンの形だけを読み、ほかの形は落とす
func pathsIgnore(src string) ([]string, error) {
	src = regexp.MustCompile(`(?m)(^| +)#.*$`).ReplaceAllString(src+"\n", "")
	src = regexp.MustCompile(`(?m)^\s*\n`).ReplaceAllString(src, "")
	if n := strings.Count(src, "paths-ignore"); n != 1 {
		return nil, fmt.Errorf("want exactly one paths-ignore, found %d", n)
	}
	block := regexp.MustCompile(
		`(?m)^on:\n(?: .*\n)*?  pull_request:\n(?:    .*\n)*?    paths-ignore:\n((?:      .*\n)*)`).FindStringSubmatch(src)
	if block == nil {
		return nil, errors.New("want a paths-ignore: block under on: and pull_request:, indented by 2 spaces per level")
	}
	item := regexp.MustCompile(`^      - (?:"([^"\\]+)"|'([^']+)')\n$`)
	var globs []string
	for line := range strings.Lines(block[1]) {
		m := item.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("unsupported item in paths-ignore (want one quoted pattern per line): %q", line)
		}
		globs = append(globs, m[1]+m[2])
	}
	if len(globs) == 0 {
		return nil, errors.New("paths-ignore has no items indented by 6 spaces")
	}

	return globs, nil
}

// どれかのパターンに一致するパスに一致する、grep -E の正規表現
func globsRegexp(globs []string) (string, error) {
	exprs := make([]string, 0, len(globs))
	for _, glob := range globs {
		expr, err := globRegexp(glob)
		if err != nil {
			return "", err
		}
		exprs = append(exprs, expr)
	}

	return strings.Join(exprs, "|"), nil
}

// * と **/ の意味は GitHub Actions のドキュメントによる
//
// https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#filter-pattern-cheat-sheet
func globRegexp(glob string) (string, error) {
	// ' は ci.yml の単一引用符の中に書けない
	if strings.ContainsAny(glob, `?+[]!\'`) {
		return "", fmt.Errorf("unsupported character in paths-ignore %q (only * and **/ are supported)", glob)
	}
	dirs := strings.SplitAfter(glob, "/")
	for i, dir := range dirs {
		switch {
		case dir == "**/":
			dirs[i] = "(.*/)?"
		case strings.Contains(dir, "**"):
			return "", fmt.Errorf("unsupported ** in paths-ignore %q (only * and **/ are supported)", glob)
		default:
			dirs[i] = strings.ReplaceAll(regexp.QuoteMeta(dir), `\*`, "[^/]*")
		}
	}

	return "^" + strings.Join(dirs, "") + "$", nil
}
