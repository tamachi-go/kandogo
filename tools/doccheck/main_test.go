package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		files   map[string]string
		want    string
		wantErr error
	}{
		{
			name: "no violations",
			files: map[string]string{
				"p/p.go": "// Package p 温度を扱う\npackage p\n",
			},
		},
		{
			name: "violations are reported as file:line",
			files: map[string]string{
				"p/p.go":         "// Package p 温度を扱う\npackage p\n\n// Foo は温度を読む\nfunc Foo() {}\n",
				"cmd/blink/m.go": "// Blink LED を点滅させる。\npackage main\n",
			},
			want: "cmd/blink/m.go:1: do not use \"。\" in comments; " +
				"write one sentence per line (write the symbol as inline code)\n" +
				"p/p.go:4: doc comment should not start with the name \"Foo\"\n",
			wantErr: errViolations,
		},
		{
			name: "markdown files are checked",
			files: map[string]string{
				"README.md":                 "# x\n\n末尾の句点。\n",
				"docs/x.md":                 "- 改行で終わる\n- 句点で終わる。\n",
				"docs/x.txt":                "Markdown 以外は見ない。\n",
				"docs/ok.md":                "文の終わりは改行\n",
				".claude/skills/x/SKILL.md": "---\nname: x\n---\n\n末尾の句点。\n",
			},
			want: ".claude/skills/x/SKILL.md:5: do not use \"。\"; " +
				"end the sentence with a line break (write the symbol as inline code)\n" +
				"README.md:3: do not use \"。\"; end the sentence with a line break (write the symbol as inline code)\n" +
				"docs/x.md:2: do not use \"。\"; end the sentence with a line break (write the symbol as inline code)\n",
			wantErr: errViolations,
		},
		{
			name: "skipped directories",
			files: map[string]string{
				".git/x.go":                    "// Package x は。\npackage x\n",
				"build/x.go":                   "// Package x は。\npackage x\n",
				"p/testdata/x.go":              "// Package x は。\npackage x\n",
				"vendor/x/x.go":                "// Package x は。\npackage x\n",
				"node_modules/x.go":            "// Package x は。\npackage x\n",
				".claude/x.md":                 "末尾の句点。\n",
				".claude/skills/x/other.md":    "末尾の句点。\n",
				".claude/skills/x/x.go":        "// Package x は。\npackage x\n",
				".claude/worktrees/x/SKILL.md": "末尾の句点。\n",
				".claude/skills/.x/SKILL.md":   "末尾の句点。\n",
				"build/x.md":                   "末尾の句点。\n",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			for name, src := range tt.files {
				path := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			var out strings.Builder
			err := run([]string{root}, &out)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("run() error = %v, want %v", err, tt.wantErr)
			}
			if got := strings.ReplaceAll(out.String(), root+string(filepath.Separator), ""); got != tt.want {
				t.Errorf("run() output =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}
