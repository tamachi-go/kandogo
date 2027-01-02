package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// mise.toml の一部の行だけの変更を省くための代入
//
// paths-ignore ではファイルの中を見分けられず、わざと揃えていないので、この形だけは比べずに許す
const miseAssignment = `ignore="$ignore|^mise\.toml\$"`

// ci.yml の ignore='...' の中身
//
// ほかの形で ignore を変えていると、比べた結果が実際の判定と違い得るので落とす
func ignoreRegexp(src string) (string, error) {
	assignment := regexp.MustCompile(`\bignore\+?=`)
	literal := regexp.MustCompile(`^ignore='([^']+)'$`)
	var found []string
	for line := range strings.Lines(src) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") || line == miseAssignment || !assignment.MatchString(line) {
			continue
		}
		m := literal.FindStringSubmatch(line)
		if m == nil {
			return "", fmt.Errorf("unsupported assignment to ignore: %s", line)
		}
		found = append(found, m[1])
	}
	if len(found) != 1 {
		return "", fmt.Errorf("want exactly one ignore='...', found %d", len(found))
	}

	return found[0], nil
}

// コメントと空行を除いた YAML の行
type yamlLine struct {
	indent int
	text   string
}

func yamlLines(src string) []yamlLine {
	var lines []yamlLine
	for line := range strings.Lines(src) {
		text := strings.TrimSpace(line)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		lines = append(lines, yamlLine{indent: len(line) - len(strings.TrimLeft(line, " ")), text: text})
	}

	return lines
}

// govulncheck.yml の pull_request の paths-ignore のパターン
//
// YAML のライブラリを依存に足さないよう、引用符で囲んだ 1 行 1 パターンの形だけを読み、ほかの形は落とす
func pathsIgnore(src string) ([]string, error) {
	lines := yamlLines(src)
	key, err := pathsIgnoreKey(lines)
	if err != nil {
		return nil, err
	}
	item := regexp.MustCompile(`^- +(?:"([^"\\]+)"|'([^']+)')(?: +#.*)?$`)
	var globs []string
	for _, line := range lines[key+1:] {
		if line.indent <= lines[key].indent && !strings.HasPrefix(line.text, "-") {
			break
		}
		m := item.FindStringSubmatch(line.text)
		if m == nil {
			return nil, fmt.Errorf("unsupported item in paths-ignore (write one quoted pattern per line): %s", line.text)
		}
		globs = append(globs, m[1]+m[2])
	}
	if len(globs) == 0 {
		return nil, errors.New("paths-ignore is empty")
	}

	return globs, nil
}

// paths-ignore の行の位置
func pathsIgnoreKey(lines []yamlLine) (int, error) {
	var keys []int
	for i, line := range lines {
		if strings.HasPrefix(line.text, "paths-ignore:") {
			keys = append(keys, i)
		}
	}
	if len(keys) != 1 {
		return 0, fmt.Errorf("want exactly one paths-ignore, found %d", len(keys))
	}
	key := keys[0]
	if lines[key].text != "paths-ignore:" {
		return 0, fmt.Errorf("unsupported form of paths-ignore: %s", lines[key].text)
	}
	if parent := parentKey(lines, key); parent != "pull_request:" {
		return 0, fmt.Errorf("paths-ignore should be under pull_request:, found under %q", parent)
	}

	return key, nil
}

// lines[i] を含む 1 つ外側の行（なければ空）
func parentKey(lines []yamlLine, i int) string {
	for j := i - 1; j >= 0; j-- {
		if lines[j].indent < lines[i].indent {
			return lines[j].text
		}
	}

	return ""
}

// GitHub Actions のパスのパターンを、同じパスに一致する正規表現にする
//
// 意味は https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#filter-pattern-cheat-sheet による
// 使っていない記号（? + [ ] !）は、読み違えたまま通さないよう落とす
func globRegexp(glob string) (string, error) {
	if strings.ContainsAny(glob, `?+[]!\`) {
		return "", fmt.Errorf("unsupported character in paths-ignore %q (only * and ** are supported)", glob)
	}
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(glob); {
		rest := glob[i:]
		switch {
		// docs/**/*.md は docs/README.md にも一致する
		case strings.HasPrefix(rest, "**/") && (i == 0 || glob[i-1] == '/'):
			b.WriteString("(.*/)?")
			i += len("**/")
		case strings.HasPrefix(rest, "**"):
			b.WriteString(".*")
			i += len("**")
		case rest[0] == '*':
			b.WriteString("[^/]*")
			i++
		default:
			end := strings.IndexByte(rest, '*')
			if end < 0 {
				end = len(rest)
			}
			b.WriteString(regexp.QuoteMeta(rest[:end]))
			i += end
		}
	}
	b.WriteString("$")

	return b.String(), nil
}
