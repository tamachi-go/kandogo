package main

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestRun(t *testing.T) {
	t.Parallel()

	const (
		ci   = "run: |\n  ignore='^a$|^[^/]*\\.md$'\n"
		vuln = "on:\n  pull_request:\n    paths-ignore:\n      - \"a\"\n      - \"*.md\"\n"
	)
	const guide = "ignore in " + ciFile + " does not match paths-ignore in " + vulnFile + "\n" +
		"If paths-ignore does not have your change yet, edit it first and run this again.\n" +
		"Once paths-ignore is right, replace the ignore line with:\n"
	tests := []struct {
		name    string
		files   map[string]string
		wantErr string
	}{
		{name: "same", files: map[string]string{ciFile: ci, vulnFile: vuln}},
		{
			name:    "added only to govulncheck.yml",
			files:   map[string]string{ciFile: ci, vulnFile: vuln + "      - \"b\"\n"},
			wantErr: guide + "  ignore='^a$|^[^/]*\\.md$|^b$'",
		},
		{
			name:    "added only to ci.yml",
			files:   map[string]string{ciFile: strings.Replace(ci, "'\n", "|^b$'\n", 1), vulnFile: vuln},
			wantErr: guide + "  ignore='^a$|^[^/]*\\.md$'",
		},
		{
			name:    "different order",
			files:   map[string]string{ciFile: "ignore='^[^/]*\\.md$|^a$'\n", vulnFile: vuln},
			wantErr: guide + "ignore='^a$|^[^/]*\\.md$'",
		},
		{name: "no ci.yml", files: map[string]string{vulnFile: vuln}, wantErr: "read " + ciFile},
		{name: "no govulncheck.yml", files: map[string]string{ciFile: ci}, wantErr: "read " + vulnFile},
		{
			name:    "no ignore",
			files:   map[string]string{ciFile: "", vulnFile: vuln},
			wantErr: ciFile + ": want exactly one",
		},
		{
			name:    "no paths-ignore",
			files:   map[string]string{ciFile: ci, vulnFile: ""},
			wantErr: vulnFile + ": want exactly one",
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

			fsys := fstest.MapFS{}
			for name, src := range tt.files {
				fsys[name] = &fstest.MapFile{Data: []byte(src)}
			}
			checkError(t, run(fsys), tt.wantErr)
		})
	}
}
