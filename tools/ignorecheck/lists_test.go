package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestGlobRegexp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		glob  string
		match []string
		not   []string
	}{
		{
			glob:  "LICENSE",
			match: []string{"LICENSE"},
			not:   []string{"license", "LICENSE2", "xLICENSE", "docs/LICENSE"},
		},
		{
			glob:  "*.md",
			match: []string{"README.md", ".a.md", ".md"},
			not:   []string{"docs/a.md", "READMEmd", "README.MD", "a.md2"},
		},
		{
			glob:  "docs/*",
			match: []string{"docs/a.md", "docs/.a"},
			not:   []string{"docs/a/b.md", "docs", "x/docs/a.md"},
		},
		{
			glob:  "docs/**",
			match: []string{"docs/a.md", "docs/a/b.md"},
			not:   []string{"docs", "docs2/a.md", "x/docs/a.md"},
		},
		{
			glob:  "docs/**/*.md",
			match: []string{"docs/a.md", "docs/a/b.md", "docs/a/b/c.md", "docs/.a/b.md"},
			not:   []string{"docs/a.txt", "docs2.md", "x/docs/a.md"},
		},
		{
			glob:  "**/README.md",
			match: []string{"README.md", "a/README.md", "a/b/README.md"},
			not:   []string{"xREADME.md"},
		},
		{
			glob:  "**.js",
			match: []string{"a.js", "a/b/c.js"},
			not:   []string{"a.jsx"},
		},
		{
			glob:  "a**/b",
			match: []string{"a/b", "ax/b", "a/x/b"},
			not:   []string{"ab"},
		},
		{
			glob:  ".claude/**/*.md",
			match: []string{".claude/skills/x/SKILL.md"},
			not:   []string{"x/.claude/a.md", "1claude/a.md"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.glob, func(t *testing.T) {
			t.Parallel()

			expr, err := globRegexp(tt.glob)
			if err != nil {
				t.Fatal(err)
			}
			re := regexp.MustCompile(expr)
			for _, path := range tt.match {
				if !re.MatchString(path) {
					t.Errorf("%q does not match %q", tt.glob, path)
				}
			}
			for _, path := range tt.not {
				if re.MatchString(path) {
					t.Errorf("%q matches %q", tt.glob, path)
				}
			}
		})
	}
}

func TestGlobRegexpUnsupported(t *testing.T) {
	t.Parallel()

	for _, glob := range []string{"*.jsx?", "a+", "[ab]", "a]", "!README.md", `a\b`} {
		t.Run(glob, func(t *testing.T) {
			t.Parallel()

			if expr, err := globRegexp(glob); err == nil {
				t.Errorf("globRegexp(%q) = %q, want an error", glob, expr)
			}
		})
	}
}

func TestIgnoreRegexp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		src     string
		want    string
		wantErr string
	}{
		{name: "one", src: "  ignore='^a$|^b$'\n", want: "^a$|^b$"},
		{name: "with mise.toml", src: "ignore='^a$'\n  " + miseAssignment + "\n", want: "^a$"},
		{name: "comment", src: "# ignore='^b$'\nignore='^a$'\n", want: "^a$"},
		{name: "use is not an assignment", src: "ignore='^a$'\ngrep -qvE \"$ignore\" <<<\"$files\"\n", want: "^a$"},
		{name: "none", src: "run: make lint\n", wantErr: "found 0"},
		{name: "only mise.toml", src: miseAssignment + "\n", wantErr: "found 0"},
		{name: "two", src: "ignore='^a$'\nignore='^b$'\n", wantErr: "found 2"},
		{name: "empty", src: "ignore=''\n", wantErr: "unsupported assignment"},
		{name: "double quoted", src: "ignore=\"^a$\"\n", wantErr: "unsupported assignment"},
		{name: "another addition", src: "ignore='^a$'\nignore=\"$ignore|^b$\"\n", wantErr: "unsupported assignment"},
		{name: "append", src: "ignore='^a$'\nignore+='|^b$'\n", wantErr: "unsupported assignment"},
		{name: "followed by a command", src: "ignore='^a$' true\n", wantErr: "unsupported assignment"},
		{name: "preceded by a command", src: "export ignore='^a$'\n", wantErr: "unsupported assignment"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ignoreRegexp(tt.src)
			checkError(t, err, tt.wantErr)
			if got != tt.want {
				t.Errorf("ignoreRegexp() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPathsIgnore(t *testing.T) {
	t.Parallel()

	const head = "on:\n  pull_request:\n    paths-ignore:\n"
	tests := []struct {
		name    string
		src     string
		want    []string
		wantErr string
	}{
		{
			name: "ends at a key with less indentation",
			src:  head + "      - \"*.md\"\n      - 'LICENSE'\n  schedule:\n    - cron: \"0 0 * * *\"\n",
			want: []string{"*.md", "LICENSE"},
		},
		{
			name: "ends at a key with the same indentation",
			src:  head + "      - \"a\"\n    branches:\n      - \"main\"\n",
			want: []string{"a"},
		},
		{name: "items at the same indentation as the key", src: head + "    - \"a\"\n", want: []string{"a"}},
		{
			name: "comments and blank lines",
			src:  head + "      # x\n\n      - \"a\" # y\n      - \"b\"\n",
			want: []string{"a", "b"},
		},
		{name: "none", src: "on:\n  pull_request:\n", wantErr: "found 0"},
		{name: "commented out", src: "on:\n  pull_request:\n    # paths-ignore:\n", wantErr: "found 0"},
		{name: "empty", src: head + "  schedule:\n", wantErr: "is empty"},
		{name: "empty at the end of the file", src: head, wantErr: "is empty"},
		{name: "empty pattern", src: head + "      - \"\"\n", wantErr: "unsupported item"},
		{name: "unquoted", src: head + "      - a\n", wantErr: "unsupported item"},
		{name: "escape", src: head + "      - \"a\\x2f\"\n", wantErr: "unsupported item"},
		{name: "continued line", src: head + "      - \"a\"\n        b\n", wantErr: "unsupported item"},
		{name: "flow sequence", src: "on:\n  pull_request:\n    paths-ignore: [\"a\"]\n", wantErr: "unsupported form"},
		{
			name:    "under another event",
			src:     "on:\n  pull_request:\n  push:\n    paths-ignore:\n      - \"a\"\n",
			wantErr: "under pull_request:",
		},
		{name: "top level", src: "paths-ignore:\n  - \"a\"\n", wantErr: "under pull_request:"},
		{
			name:    "two",
			src:     head + "      - \"a\"\n  push:\n    paths-ignore:\n      - \"a\"\n",
			wantErr: "found 2",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := pathsIgnore(tt.src)
			checkError(t, err, tt.wantErr)
			if !slices.Equal(got, tt.want) {
				t.Errorf("pathsIgnore() = %q, want %q", got, tt.want)
			}
		})
	}
}

// want が空ならエラーがないことを、空でなければ want を含むエラーかを確かめる
func checkError(t *testing.T, err error, want string) {
	t.Helper()

	switch {
	case want == "" && err != nil:
		t.Errorf("error = %v, want nil", err)
	case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
		t.Errorf("error = %v, want one containing %q", err, want)
	}
}
