package main

import (
	"bytes"
	"errors"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestStripCgo(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		src          string
		wantStripped bool
		want         string
	}{
		{
			name: "no cgo",
			src: `package p

import "unsafe"

var _ = unsafe.Pointer(nil)
`,
			wantStripped: false,
			want: `package p

import "unsafe"

var _ = unsafe.Pointer(nil)
`,
		},
		{
			name: "C import only",
			src: `package p

import "C"

const X = 1
`,
			wantStripped: true,
			want: `package p

const X = 1
`,
		},
		{
			name: "C in func body, const, and unused import after strip",
			src: `package p

import "C"
import "unsafe"

const base = C.XIP_BASE

func call(b []byte) int {
	C.f((*C.uint8_t)(unsafe.Pointer(&b[0])))
	return 1
}
`,
			wantStripped: true,
			want: `package p

const base = 0

func call(b []byte) int { panic("cgo") }
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, "p.go", tt.src, parser.ParseComments)
			if err != nil {
				t.Fatal(err)
			}
			if got := stripCgo(fset, f); got != tt.wantStripped {
				t.Errorf("stripCgo() = %v, want %v", got, tt.wantStripped)
			}
			var buf bytes.Buffer
			if err := format.Node(&buf, fset, f); err != nil {
				t.Fatal(err)
			}
			if got := buf.String(); got != tt.want {
				t.Errorf("stripCgo() result:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestLookupEnv(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  []string
		key  string
		want string
	}{
		{name: "missing", env: []string{"A=1"}, key: "B", want: ""},
		{name: "found", env: []string{"A=1", "B=2"}, key: "B", want: "2"},
		{name: "last wins", env: []string{"A=1", "A=2"}, key: "A", want: "2"},
		{name: "value contains =", env: []string{"GOFLAGS=-tags=a,b"}, key: "GOFLAGS", want: "-tags=a,b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := lookupEnv(tt.env, tt.key); got != tt.want {
				t.Errorf("lookupEnv(%q, %q) = %q, want %q", tt.env, tt.key, got, tt.want)
			}
		})
	}
}

func TestToPackagesErrors(t *testing.T) {
	t.Parallel()

	fset := token.NewFileSet()
	f := fset.AddFile("p.go", -1, 100)
	f.SetLines([]int{0, 10})
	pos := f.Pos(13)
	_, parseErr := parser.ParseFile(token.NewFileSet(), "q.go", "package q\n\nfunc Broken() { _ = }\n", 0)

	tests := []struct {
		name string
		err  error
		want []packages.Error
	}{
		{
			name: "type error keeps position",
			err:  types.Error{Fset: fset, Pos: pos, Msg: "overflow"},
			want: []packages.Error{{Pos: "p.go:2:4", Msg: "overflow", Kind: packages.TypeError}},
		},
		{
			name: "syntax error keeps position",
			err:  parseErr,
			want: []packages.Error{{Pos: "q.go:3:21", Msg: "expected operand, found '}'", Kind: packages.ParseError}},
		},
		{
			name: "other error has no position",
			err:  errors.New("import not found"),
			want: []packages.Error{{Msg: "import not found", Kind: packages.UnknownError}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := toPackagesErrors(fset, tt.err); !slices.Equal(got, tt.want) {
				t.Errorf("toPackagesErrors() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestHandleTypeErrors(t *testing.T) {
	t.Parallel()

	typeErrs := []error{errors.New("overflow")}
	tests := []struct {
		name       string
		id         string
		typeErrs   []error
		stripped   bool
		wantErrs   []packages.Error
		wantFailed bool
	}{
		{name: "no type errors", id: "dep", typeErrs: nil},
		{
			name:     "root reports to p.Errors",
			id:       "root",
			typeErrs: typeErrs,
			wantErrs: []packages.Error{{Msg: "overflow", Kind: packages.UnknownError}},
		},
		{name: "stripped dependency is ignored", id: "dep", typeErrs: typeErrs, stripped: true},
		{name: "other dependency fails", id: "dep", typeErrs: typeErrs, wantFailed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := &checker{roots: map[string]bool{"root": true}, fset: token.NewFileSet()}
			p := &packages.Package{ID: tt.id}
			err := c.handleTypeErrors(p, tt.typeErrs, tt.stripped)
			if gotFailed := err != nil; gotFailed != tt.wantFailed {
				t.Errorf("handleTypeErrors() error = %v, want failure %v", err, tt.wantFailed)
			}
			if !slices.Equal(p.Errors, tt.wantErrs) {
				t.Errorf("p.Errors = %+v, want %+v", p.Errors, tt.wantErrs)
			}
		})
	}
}
