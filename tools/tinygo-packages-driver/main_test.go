package main

import (
	"bytes"
	"go/format"
	"go/parser"
	"go/token"
	"testing"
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
