package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCompare(t *testing.T) {
	t.Parallel()

	const expr = `^([^/]+|docs/.+|\.claude/.+)\.md$|^LICENSE$|^case/.*\.stl$|^tools/(spell|prose)\.sh$`
	globs := []string{
		"*.md", "docs/**/*.md", ".claude/**/*.md", "LICENSE", "case/**/*.stl", "tools/spell.sh", "tools/prose.sh",
	}
	onlyCI := func(path string) string {
		return `"` + path + `" is skipped only by .github/workflows/ci.yml (ignore)`
	}
	onlyVuln := func(path, glob string) string {
		return `"` + path + `" is skipped only by .github/workflows/govulncheck.yml (paths-ignore "` + glob + `")`
	}
	tests := []struct {
		name  string
		expr  string
		globs []string
		want  []string
	}{
		{name: "same", expr: expr, globs: globs},
		{name: "added only to ci.yml", expr: expr + `|^a$`, globs: globs, want: []string{onlyCI("a")}},
		{
			name: "added only to govulncheck.yml", expr: expr, globs: slices.Concat(globs, []string{"a", "b/c"}),
			want: []string{onlyVuln("a", "a"), onlyVuln("b/c", "b/c")},
		},
		{
			name: "different on both sides", expr: `^a$`, globs: []string{"b"},
			want: []string{onlyVuln("b", "b"), onlyCI("a")},
		},
		{
			name: "glob does not cross directories", expr: `^docs/.+\.md$`, globs: []string{"docs/*.md"},
			want: []string{onlyCI("docs/a/a.md")},
		},
		{
			name: "glob crosses directories", expr: `^docs/[^/]+\.md$`, globs: []string{"docs/**/*.md"},
			want: []string{onlyVuln("docs/a/a.md", "docs/**/*.md")},
		},
		{
			name: "glob with any extension", expr: `^docs/.+\.md$`, globs: []string{"docs/**"},
			want: []string{onlyVuln("docs/a", "docs/**")},
		},
		{
			name: "glob anywhere in the repository", expr: `^docs/.+\.md$`, globs: []string{"**/docs/**/*.md"},
			want: []string{onlyVuln("a/docs/a.md", "**/docs/**/*.md")},
		},
		{name: "no ^", expr: `a$`, globs: []string{"a"}, want: []string{onlyCI("aa")}},
		{name: "no $", expr: `^a`, globs: []string{"a"}, want: []string{onlyCI("aa")}},
		{name: "unescaped dot", expr: `^a.b$`, globs: []string{"a.b"}, want: []string{onlyCI("aab")}},
		{name: "empty alternative", expr: `^a$|`, globs: []string{"a"}, want: []string{onlyCI("b")}},
		{name: "case", expr: `^a$`, globs: []string{"A"}, want: []string{onlyVuln("A", "A"), onlyCI("a")}},
		{name: "non-ASCII", expr: `^[^é/]+$`, globs: []string{"*"}, want: []string{onlyVuln("é", "*")}},
		{name: "only a space", expr: `^[^ /]+$`, globs: []string{"*"}, want: []string{onlyVuln(" ", "*")}},
		{name: "dotfile", expr: `^[^/.][^/]*$`, globs: []string{"*"}, want: []string{onlyVuln(".", "*")}},
		{name: "name without a base is exempt", expr: `^docs/[^/]+\.md$`, globs: []string{"docs/*.md"}},
		{
			name: "only .md is exempt", expr: `^docs/[^/]+\.txt$`, globs: []string{"docs/*.txt"},
			want: []string{onlyVuln("docs/.txt", "docs/*.txt")},
		},
		{name: "empty path elements are not compared", expr: `^a/b$|^/a$|^a/$|^a//b$`, globs: []string{"a/b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := compare(tt.expr, tt.globs)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("compare() =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	const (
		ci   = "run: |\n  ignore='^a$'\n"
		vuln = "on:\n  pull_request:\n    paths-ignore:\n      - \"a\"\n"
	)
	tests := []struct {
		name    string
		files   map[string]string
		want    string
		wantErr string
	}{
		{name: "same", files: map[string]string{ciFile: ci, vulnFile: vuln}},
		{
			name:    "different",
			files:   map[string]string{ciFile: ci, vulnFile: vuln + "      - \"b\"\n"},
			want:    "\"b\" is skipped only by .github/workflows/govulncheck.yml (paths-ignore \"b\")\n",
			wantErr: errMismatch.Error(),
		},
		{name: "no ci.yml", files: map[string]string{vulnFile: vuln}, wantErr: "read " + ciFile},
		{name: "no govulncheck.yml", files: map[string]string{ciFile: ci}, wantErr: "read " + vulnFile},
		{name: "no ignore", files: map[string]string{ciFile: "", vulnFile: vuln}, wantErr: ciFile + ": want exactly one"},
		{
			name:    "no paths-ignore",
			files:   map[string]string{ciFile: ci, vulnFile: ""},
			wantErr: vulnFile + ": want exactly one",
		},
		{
			name:    "invalid regexp",
			files:   map[string]string{ciFile: "ignore='^(a$'\n", vulnFile: vuln},
			wantErr: ciFile + ": ignore: parse regexp",
		},
		{
			name:    "unsupported glob",
			files:   map[string]string{ciFile: ci, vulnFile: vuln + "      - \"!b\"\n"},
			wantErr: vulnFile + ": unsupported character",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o750); err != nil {
				t.Fatal(err)
			}
			for name, src := range tt.files {
				if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			var out strings.Builder
			checkError(t, run(root, &out), tt.wantErr)
			if got := out.String(); got != tt.want {
				t.Errorf("run() output = %q, want %q", got, tt.want)
			}
		})
	}
}
