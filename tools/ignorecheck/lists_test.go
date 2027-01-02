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
		want  string
		match []string
		not   []string
	}{
		{
			glob:  "*.md",
			want:  `^[^/]*\.md$`,
			match: []string{"README.md", ".a.md", ".md"},
			not:   []string{"docs/a.md", "READMEmd", "README.MD", "a.md2"},
		},
		{
			glob:  "docs/**/*.md",
			want:  `^docs/(.*/)?[^/]*\.md$`,
			match: []string{"docs/a.md", "docs/a/b.md", "docs/a/b/c.md", "docs/\u65e5\u672c.md", "docs/.md"},
			not:   []string{"docs_a.md", "docs.md", "x/docs/a.md", "docs/a.txt"},
		},
		{
			glob:  ".claude/**/*.md",
			want:  `^\.claude/(.*/)?[^/]*\.md$`,
			match: []string{".claude/a.md", ".claude/skills/x/SKILL.md"},
			not:   []string{"x/.claude/a.md", "1claude/a.md"},
		},
		{
			glob:  "LICENSE",
			want:  `^LICENSE$`,
			match: []string{"LICENSE"},
			not:   []string{"license", "LICENSE2", "xLICENSE", "docs/LICENSE"},
		},
		{
			glob:  ".github/dependabot.yml",
			want:  `^\.github/dependabot\.yml$`,
			match: []string{".github/dependabot.yml"},
			not:   []string{".github/dependabot-yml", "a.github/dependabot.yml"},
		},
		{
			glob:  "case/**/*.stl",
			want:  `^case/(.*/)?[^/]*\.stl$`,
			match: []string{"case/a.stl", "case/a/b.stl"},
			not:   []string{"case/a.md", "case.stl"},
		},
		{
			glob:  "docs/*",
			want:  `^docs/[^/]*$`,
			match: []string{"docs/a.md"},
			not:   []string{"docs/a/b.md", "docs"},
		},
		{
			glob:  "**/a.md",
			want:  `^(.*/)?a\.md$`,
			match: []string{"a.md", "x/a.md", "x/y/a.md"},
			not:   []string{"xa.md", "x/ya.md"},
		},
		{
			glob:  "a(b|c){1}$^",
			want:  `^a\(b\|c\)\{1\}\$\^$`,
			match: []string{"a(b|c){1}$^"},
			not:   []string{"ab"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.glob, func(t *testing.T) {
			t.Parallel()

			got, err := globRegexp(tt.glob)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("globRegexp(%q) = %q, want %q", tt.glob, got, tt.want)
			}
			re := regexp.MustCompile(got)
			for _, path := range tt.match {
				if !re.MatchString(path) {
					t.Errorf("%q does not match %q", got, path)
				}
			}
			for _, path := range tt.not {
				if re.MatchString(path) {
					t.Errorf("%q matches %q", got, path)
				}
			}
		})
	}
}

func TestGlobRegexpUnsupported(t *testing.T) {
	t.Parallel()

	globs := []string{
		"a?", "a+", "[a", "a]", "!README.md", `a\b`, "a'b",
		"**", "docs/**", "**.js", "a**/b", "**a/b", "***/a",
	}
	for _, glob := range globs {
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
		name       string
		src        string
		wantIndent string
		want       string
		wantErr    string
	}{
		{name: "one", src: "  ignore='^a$|^b$'\n", wantIndent: "  ", want: "^a$|^b$"},
		{name: "with mise.toml", src: "ignore='^a$'\nignore=\"$ignore|^mise\\.toml\\$\"\n", want: "^a$"},
		{name: "comment", src: "# ignore='^b$'\nignore='^a$'\n", want: "^a$"},
		{name: "none", src: "run: make lint\n", wantErr: "found 0"},
		{name: "two", src: "ignore='^a$'\nignore='^b$'\n", wantErr: "found 2"},
		{name: "double quoted", src: "ignore=\"^a$\"\n", wantErr: "found 0"},
		{name: "followed by a command", src: "ignore='^a$' true\n", wantErr: "found 0"},
		{name: "another variable", src: "my_ignore='^a$'\n", wantErr: "found 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			indent, got, err := ignoreRegexp(tt.src)
			checkError(t, err, tt.wantErr)
			if indent != tt.wantIndent || got != tt.want {
				t.Errorf("ignoreRegexp() = %q, %q, want %q, %q", indent, got, tt.wantIndent, tt.want)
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
		{
			name: "after other keys",
			src: "on:\n  push:\n  pull_request:\n    branches:\n      - \"main\"\n" +
				"    paths-ignore:\n      - \"a\"\n",
			want: []string{"a"},
		},
		{name: "no newline at the end of the file", src: head + "      - \"a\"", want: []string{"a"}},
		{name: "items at the same indentation as the key", src: head + "    - \"a\"\n", wantErr: "has no items"},
		{name: "nested item", src: head + "      - \"a\"\n        - \"b\"\n", wantErr: "unsupported item"},
		{
			name: "comments and blank lines",
			src:  head + "      # x\n\n      - \"a\" # y\n      - \"b\"\n",
			want: []string{"a", "b"},
		},
		{
			name: "comments after the keys",
			src:  "on:\n  pull_request: # x\n    paths-ignore: # y\n      - \"a\"\n",
			want: []string{"a"},
		},
		{name: "none", src: "on:\n  pull_request:\n", wantErr: "found 0"},
		{name: "commented out", src: "on:\n  pull_request:\n    # paths-ignore:\n", wantErr: "found 0"},
		{name: "empty", src: head + "  schedule:\n", wantErr: "has no items"},
		{name: "empty at the end of the file", src: head, wantErr: "has no items"},
		{name: "empty pattern", src: head + "      - \"\"\n", wantErr: "unsupported item"},
		{name: "unquoted", src: head + "      - a\n", wantErr: "unsupported item"},
		{name: "escape", src: head + "      - \"a\\x2f\"\n", wantErr: "unsupported item"},
		{name: "# in a pattern", src: head + "      - \"a #b\"\n", wantErr: "unsupported item"},
		{name: "continued line", src: head + "      - \"a\"\n        b\n", wantErr: "unsupported item"},
		{
			name:    "flow sequence",
			src:     "on:\n  pull_request:\n    paths-ignore: [\"a\"]\n",
			wantErr: "want a paths-ignore: block",
		},
		{
			name:    "under another event",
			src:     "on:\n  pull_request:\n  push:\n    paths-ignore:\n      - \"a\"\n",
			wantErr: "want a paths-ignore: block",
		},
		{
			name:    "not under on",
			src:     "jobs:\n  pull_request:\n    paths-ignore:\n      - \"a\"\n",
			wantErr: "want a paths-ignore: block",
		},
		{name: "top level", src: "paths-ignore:\n  - \"a\"\n", wantErr: "want a paths-ignore: block"},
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
