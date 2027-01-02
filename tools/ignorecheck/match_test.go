package main

import (
	"regexp"
	"testing"
)

func TestMatcher(t *testing.T) {
	t.Parallel()

	exprs := []string{
		`^([^/]+|docs/.+)\.md$`,
		`^LICENSE$`,
		`^LICENSE`,
		`LICENSE$`,
		`LICENSE`,
		`^tools/(spell|prose)\.sh$`,
		`^a{2,3}$`,
		`^[[:digit:]]+$`,
		`^x?$|^$`,
	}
	paths := []string{
		"", "x", "xx", "a", "aa", "aaa", "aaaa", "0", "10", "1a",
		"README.md", "READMEmd", ".md", "docs/.md", "docs/a.md", "docs/a/b.md", "x/docs/a.md",
		"LICENSE", "LICENSE2", "xLICENSE", "xLICENSE2", "LICENSe",
		"tools/spell.sh", "tools/prose.sh", "tools/x.sh",
	}
	for _, expr := range exprs {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()

			m, err := newMatcher(expr)
			if err != nil {
				t.Fatal(err)
			}
			re := regexp.MustCompilePOSIX(expr)
			for _, path := range paths {
				s, prev := m.start(), rune(-1)
				for _, r := range path {
					s = m.step(s, prev, r)
					prev = r
				}
				if got, want := m.accepts(s, prev), re.MatchString(path); got != want {
					t.Errorf("match(%q) = %v, want %v", path, got, want)
				}
			}
		})
	}
}

func TestNewMatcherError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		expr string
	}{
		{name: "unclosed group", expr: `^(docs$`},
		{name: "unclosed class", expr: `^[a$`},
		{name: "perl class", expr: `^\d$`},
		{name: "word boundary", expr: `\bdocs`},
		{name: "perl group", expr: `(?i)docs`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := newMatcher(tt.expr); err == nil {
				t.Errorf("newMatcher(%q) error = nil, want an error", tt.expr)
			}
		})
	}
}
