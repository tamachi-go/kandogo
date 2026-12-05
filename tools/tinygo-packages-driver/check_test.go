package main

import (
	"bytes"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/gcexportdata"
	"golang.org/x/tools/go/packages"
)

const (
	depPath  = "example.com/dep"
	rootPath = "example.com/p"
)

func newTestChecker(t *testing.T) *checker {
	t.Helper()

	return &checker{
		roots:    map[string]bool{rootPath: true},
		fset:     token.NewFileSet(),
		sizes:    types.SizesFor("gc", "arm"),
		overlay:  map[string][]byte{},
		cacheDir: t.TempDir(),
	}
}

// readExport golangci-lint が依存の型を得るのと同じく、ExportFile を gcexportdata で読む
func readExport(t *testing.T, path, pkgPath string) *types.Package {
	t.Helper()

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := gcexportdata.Read(bytes.NewReader(b), token.NewFileSet(), map[string]*types.Package{}, pkgPath)
	if err != nil {
		t.Fatal(err)
	}
	return pkg
}

func TestCheck(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		pkgPath string
		src     string
		// overlay なら src をディスクに書かず c.overlay で渡す
		overlay      bool
		wantFailed   bool
		wantErrKinds []packages.ErrorKind
		wantStripped bool
		// wantExport 書き出した export data から引けるはずの名前
		wantExport string
	}{
		{name: "unsafe", pkgPath: "unsafe"},
		{
			name:       "dependency imports checked package",
			pkgPath:    "example.com/q",
			src:        "package q\n\nimport \"example.com/dep\"\n\nconst M = dep.N\n",
			wantExport: "M",
		},
		{
			name:       "overlay replaces file on disk",
			pkgPath:    "example.com/q",
			src:        "package q\n\nconst M = 1\n",
			overlay:    true,
			wantExport: "M",
		},
		{
			name:         "root type error is reported",
			pkgPath:      rootPath,
			src:          "package p\n\nvar V int = \"x\"\n",
			wantErrKinds: []packages.ErrorKind{packages.TypeError},
			wantExport:   "V",
		},
		{
			name:         "root syntax error is reported",
			pkgPath:      rootPath,
			src:          "package p\n\nvar V = \n",
			wantErrKinds: []packages.ErrorKind{packages.ParseError},
		},
		{
			name:       "dependency type error fails",
			pkgPath:    "example.com/q",
			src:        "package q\n\nvar V int = \"x\"\n",
			wantFailed: true,
		},
		{
			name:       "dependency syntax error fails",
			pkgPath:    "example.com/q",
			src:        "package q\n\nvar V = \n",
			wantFailed: true,
		},
		{
			name:       "dependency missing import fails",
			pkgPath:    "example.com/q",
			src:        "package q\n\nimport \"example.com/missing\"\n\nconst M = missing.N\n",
			wantFailed: true,
		},
		{
			name:    "cgo dependency is stripped and its type errors are ignored",
			pkgPath: "example.com/q",
			// 型の位置の C.int は近似しないので型エラーになる
			src:          "package q\n\nimport \"C\"\n\nvar V C.int\n\nfunc F() { C.f() }\n",
			wantStripped: true,
			wantExport:   "F",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestChecker(t)
			p := newCheckTarget(t, c, tt.pkgPath, tt.src, tt.overlay)

			err := c.check(p)
			if gotFailed := err != nil; gotFailed != tt.wantFailed {
				t.Fatalf("check() error = %v, want failure %v", err, tt.wantFailed)
			}
			if tt.wantFailed {
				return
			}
			if got := errorKinds(p.Errors); !slices.Equal(got, tt.wantErrKinds) {
				t.Errorf("p.Errors = %+v, want kinds %v", p.Errors, tt.wantErrKinds)
			}
			if p.Types == nil || p.Types.Path() != tt.pkgPath {
				t.Errorf("p.Types = %v, want package %s", p.Types, tt.pkgPath)
			}
			verifyCompiledGoFiles(t, p, tt.wantStripped)
			if tt.wantExport != "" {
				verifyExport(t, c, p, tt.wantExport)
			}
		})
	}
}

// newCheckTarget 型検査済みの depPath を import できる、src を GoFiles に持つパッケージを用意する
// src が空ならファイルを持たない
func newCheckTarget(t *testing.T, c *checker, pkgPath, src string, overlay bool) *packages.Package {
	t.Helper()

	srcDir := t.TempDir()
	dep := &packages.Package{ID: depPath, PkgPath: depPath, GoFiles: []string{filepath.Join(srcDir, "dep.go")}}
	if err := os.WriteFile(dep.GoFiles[0], []byte("package dep\n\nconst N = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.check(dep); err != nil {
		t.Fatal(err)
	}

	p := &packages.Package{ID: pkgPath, PkgPath: pkgPath, Imports: map[string]*packages.Package{depPath: dep}}
	if src == "" {
		return p
	}
	name := filepath.Join(srcDir, "p.go")
	p.GoFiles = []string{name}
	if overlay {
		c.overlay[name] = []byte(src)
	} else if err := os.WriteFile(name, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func errorKinds(errs []packages.Error) []packages.ErrorKind {
	kinds := make([]packages.ErrorKind, 0, len(errs))
	for _, e := range errs {
		kinds = append(kinds, e.Kind)
	}
	return kinds
}

func verifyCompiledGoFiles(t *testing.T, p *packages.Package, wantStripped bool) {
	t.Helper()

	if len(p.CompiledGoFiles) != len(p.GoFiles) {
		t.Fatalf("p.CompiledGoFiles = %v, want as many as p.GoFiles %v", p.CompiledGoFiles, p.GoFiles)
	}
	gotStripped := !slices.Equal(p.CompiledGoFiles, p.GoFiles)
	if gotStripped != wantStripped {
		t.Errorf("p.CompiledGoFiles = %v, want stripped %v", p.CompiledGoFiles, wantStripped)
	}
	if !gotStripped {
		return
	}
	b, err := os.ReadFile(p.CompiledGoFiles[0])
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte(`"C"`)) {
		t.Errorf("stripped file still imports C:\n%s", b)
	}
}

func verifyExport(t *testing.T, c *checker, p *packages.Package, name string) {
	t.Helper()

	if filepath.Dir(p.ExportFile) != c.cacheDir {
		t.Errorf("p.ExportFile = %q, want in %q", p.ExportFile, c.cacheDir)
	}
	if pkg := readExport(t, p.ExportFile, p.PkgPath); pkg.Scope().Lookup(name) == nil {
		t.Errorf("export data of %s has no %s", p.PkgPath, name)
	}
}

func TestImporterOf(t *testing.T) {
	t.Parallel()

	depTypes := types.NewPackage(depPath, "dep")
	p := &packages.Package{ID: rootPath, Imports: map[string]*packages.Package{
		depPath:                 {ID: depPath, Types: depTypes},
		"example.com/unchecked": {ID: "example.com/unchecked"},
	}}
	tests := []struct {
		name       string
		path       string
		want       *types.Package
		wantFailed bool
	}{
		{name: "unsafe", path: "unsafe", want: types.Unsafe},
		{name: "checked import", path: depPath, want: depTypes},
		{name: "not imported", path: "example.com/other", wantFailed: true},
		{name: "not yet checked", path: "example.com/unchecked", wantFailed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := importerOf(p).Import(tt.path)
			if gotFailed := err != nil; gotFailed != tt.wantFailed {
				t.Fatalf("Import(%q) error = %v, want failure %v", tt.path, err, tt.wantFailed)
			}
			if got != tt.want {
				t.Errorf("Import(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestWriteFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// existing 先に書いておく内容
		existing   []string
		data       string
		missingDir bool
		wantFailed bool
		wantFiles  int
	}{
		{name: "new content", data: "a", wantFiles: 1},
		{name: "same content is reused", existing: []string{"a"}, data: "a", wantFiles: 1},
		{name: "different content is another file", existing: []string{"a"}, data: "b", wantFiles: 2},
		{name: "missing cache dir fails", data: "a", missingDir: true, wantFailed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := &checker{cacheDir: t.TempDir()}
			if tt.missingDir {
				c.cacheDir = filepath.Join(c.cacheDir, "missing")
			}
			for _, d := range tt.existing {
				if _, err := c.writeFile([]byte(d), ".a"); err != nil {
					t.Fatal(err)
				}
			}

			path, err := c.writeFile([]byte(tt.data), ".a")
			if gotFailed := err != nil; gotFailed != tt.wantFailed {
				t.Fatalf("writeFile() error = %v, want failure %v", err, tt.wantFailed)
			}
			if tt.wantFailed {
				return
			}
			verifyWritten(t, path, tt.data)
			// 一時ファイルが残っていないことも見る
			if got := countFiles(t, c.cacheDir); got != tt.wantFiles {
				t.Errorf("cache dir has %d files, want %d", got, tt.wantFiles)
			}
		})
	}
}

func verifyWritten(t *testing.T, path, data string) {
	t.Helper()

	if got, err := os.ReadFile(path); err != nil || string(got) != data {
		t.Errorf("content of %s = %q, %v, want %q", path, got, err, data)
	}
	if !strings.HasSuffix(path, ".a") {
		t.Errorf("writeFile() = %q, want suffix .a", path)
	}
}

func countFiles(t *testing.T, dir string) int {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestWithTinygoInfo(t *testing.T) {
	t.Parallel()

	const info = `{"goroot":"/tinygo/goroot","goos":"linux","goarch":"arm","goarm":"6","build_tags":["rp2040","tinygo"]}`
	tinygoVars := []string{
		"GOROOT=/tinygo/goroot",
		"GOOS=linux",
		"GOARCH=arm",
		"GOARM=6",
	}
	tests := []struct {
		name       string
		env        []string
		out        string
		want       []string
		wantFailed bool
	}{
		{
			name: "appends tinygo settings",
			env:  []string{"HOME=/home"},
			out:  info,
			want: slices.Concat([]string{"HOME=/home"}, tinygoVars,
				[]string{"GOFLAGS=-tags=rp2040,tinygo", "CGO_ENABLED=1", "GOPACKAGESDRIVER=off"}),
		},
		{
			name: "keeps existing GOFLAGS",
			env:  []string{"GOFLAGS=-mod=mod"},
			out:  info,
			want: slices.Concat([]string{"GOFLAGS=-mod=mod"}, tinygoVars,
				[]string{"GOFLAGS=-mod=mod -tags=rp2040,tinygo", "CGO_ENABLED=1", "GOPACKAGESDRIVER=off"}),
		},
		{name: "invalid json fails", out: "not json", wantFailed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := withTinygoInfo(tt.env, []byte(tt.out))
			if gotFailed := err != nil; gotFailed != tt.wantFailed {
				t.Fatalf("withTinygoInfo() error = %v, want failure %v", err, tt.wantFailed)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("withTinygoInfo() = %q, want %q", got, tt.want)
			}
		})
	}
}
