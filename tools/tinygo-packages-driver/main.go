// Tinygo-packages-driver は golangci-lint で TinyGo 向けコードを解析するための GOPACKAGESDRIVER。
//
// golangci-lint は依存パッケージの型情報を gc の export data から読むが、TinyGo の GOROOT
// （machine, runtime/volatile など）は gc ではコンパイルできない。そこで TINYGO_TARGET の
// `tinygo info` から得た GOROOT・GOOS/GOARCH・ビルドタグで go list し、全パッケージを
// go/types でソースから型検査して export data を自前で書き出す。
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/ast/astutil"
	"golang.org/x/tools/go/gcexportdata"
	"golang.org/x/tools/go/packages"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tinygo-packages-driver:", err)
		os.Exit(1)
	}
}

func run() error {
	var req packages.DriverRequest
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		return fmt.Errorf("decode request: %w", err)
	}

	env, err := tinygoEnv(req.Env)
	if err != nil {
		return err
	}
	cfg := &packages.Config{
		// NeedCompiledGoFiles を要求すると go list が C コンパイラで cgo を処理しようとして失敗する。
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedImports |
			packages.NeedDeps | packages.NeedModule | packages.NeedEmbedFiles,
		Env:        env,
		BuildFlags: req.BuildFlags,
		Tests:      req.Tests,
		Overlay:    req.Overlay,
	}
	roots, err := packages.Load(cfg, os.Args[1:]...)
	if err != nil {
		return fmt.Errorf("load packages: %w", err)
	}

	cacheDir := lookupEnv(env, "TINYGO_PACKAGES_DRIVER_CACHE")
	if cacheDir == "" {
		return errors.New("TINYGO_PACKAGES_DRIVER_CACHE is not set")
	}
	if err := os.MkdirAll(cacheDir, 0o750); err != nil {
		return err
	}
	arch := lookupEnv(env, "GOARCH")
	c := &checker{
		roots:    make(map[string]bool, len(roots)),
		debug:    lookupEnv(env, "TINYGO_PACKAGES_DRIVER_DEBUG") == "1",
		fset:     token.NewFileSet(),
		sizes:    types.SizesFor("gc", arch),
		overlay:  req.Overlay,
		cacheDir: cacheDir,
	}

	resp := &packages.DriverResponse{Compiler: "gc", Arch: arch}
	for _, p := range roots {
		resp.Roots = append(resp.Roots, p.ID)
		c.roots[p.ID] = true
	}
	// post-order なので依存パッケージが先に型検査される。
	packages.Visit(roots, nil, func(p *packages.Package) {
		if err == nil {
			err = c.check(p)
		}
		resp.Packages = append(resp.Packages, p)
	})
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(resp)
}

func tinygoEnv(env []string) ([]string, error) {
	target := lookupEnv(env, "TINYGO_TARGET")
	if target == "" {
		return nil, errors.New("TINYGO_TARGET is not set")
	}
	cmd := exec.Command("tinygo", "info", "-json", "-target", target)
	cmd.Env = env
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("tinygo info -target %s: %w", target, err)
	}
	var info struct {
		GOROOT    string   `json:"goroot"`
		GOOS      string   `json:"goos"`
		GOARCH    string   `json:"goarch"`
		GOARM     string   `json:"goarm"`
		BuildTags []string `json:"build_tags"`
	}
	if err := json.Unmarshal(out, &info); err != nil {
		return nil, fmt.Errorf("decode tinygo info: %w", err)
	}
	goflags := strings.TrimSpace(lookupEnv(env, "GOFLAGS") + " -tags=" + strings.Join(info.BuildTags, ","))
	return append(append([]string{}, env...),
		"GOROOT="+info.GOROOT,
		"GOOS="+info.GOOS,
		"GOARCH="+info.GOARCH,
		"GOARM="+info.GOARM,
		"GOFLAGS="+goflags,
		// TinyGo は cgo を使うファイルもビルド対象にする。
		"CGO_ENABLED=1",
		// 内部の go list で自分自身が呼ばれないようにする。
		"GOPACKAGESDRIVER=off",
	), nil
}

// lookupEnv は os.Getenv と同じく、同じキーが複数あれば後の値を返す。
func lookupEnv(env []string, key string) string {
	v := ""
	for _, kv := range env {
		if k, val, ok := strings.Cut(kv, "="); ok && k == key {
			v = val
		}
	}
	return v
}

type checker struct {
	roots    map[string]bool
	debug    bool
	fset     *token.FileSet
	sizes    types.Sizes
	overlay  map[string][]byte
	cacheDir string
}

// check は lint 対象（root）の型エラーを p.Errors に入れて golangci-lint に報告させる。
// golangci-lint 自身の再検査はホストの GOARCH（64bit）で行われ、`var n int = 1 << 32` のような
// 32bit の ARM でだけ起きるエラーを見逃すため。
func (c *checker) check(p *packages.Package) error {
	if p.PkgPath == "unsafe" {
		p.CompiledGoFiles = p.GoFiles
		p.Types = types.Unsafe
		return nil
	}

	p.CompiledGoFiles = make([]string, 0, len(p.GoFiles))
	files := make([]*ast.File, 0, len(p.GoFiles))
	stripped := false
	for _, name := range p.GoFiles {
		var src any
		if b, ok := c.overlay[name]; ok {
			src = b
		}
		f, err := parser.ParseFile(c.fset, name, src, parser.ParseComments)
		// 構文エラーでも途中までの AST が返るので、f ではなく err で判定する。
		if err != nil {
			if f == nil || !c.roots[p.ID] {
				return fmt.Errorf("parse %s: %w", name, err)
			}
			p.Errors = append(p.Errors, toPackagesErrors(c.fset, err)...)
		}
		compiled := name
		// golangci-lint は facts 計算のために依存パッケージを CompiledGoFiles から読み直すことがあるため、
		// cgo を取り除いた版を渡す。
		if stripCgo(c.fset, f) {
			stripped = true
			if compiled, err = c.writeGoFile(f, name); err != nil {
				return err
			}
		}
		p.CompiledGoFiles = append(p.CompiledGoFiles, compiled)
		files = append(files, f)
	}

	var typeErrs []error
	conf := &types.Config{
		Importer: importerFunc(func(path string) (*types.Package, error) {
			if path == "unsafe" {
				return types.Unsafe, nil
			}
			dep, ok := p.Imports[path]
			if !ok || dep.Types == nil {
				return nil, fmt.Errorf("%s: import %q not found", p.ID, path)
			}
			return dep.Types, nil
		}),
		Sizes: c.sizes,
		Error: func(err error) { typeErrs = append(typeErrs, err) }, // 最後まで検査させる
	}
	p.Types, _ = conf.Check(p.PkgPath, c.fset, files, nil)
	if c.debug {
		for _, err := range typeErrs {
			fmt.Fprintf(os.Stderr, "tinygo-packages-driver: %s: %v\n", p.ID, err)
		}
	}
	switch {
	case len(typeErrs) == 0:
	case c.roots[p.ID]:
		for _, err := range typeErrs {
			p.Errors = append(p.Errors, toPackagesErrors(c.fset, err)...)
		}
	case !stripped:
		// cgo を近似したパッケージは型エラーが出得るので許容する。それ以外の依存の型エラーは
		// 近似の破綻か環境の不整合なので、黙って不正確な lint 結果を出さずに失敗させる。
		return fmt.Errorf("type errors in dependency %s: %w", p.ID, errors.Join(typeErrs...))
	}

	var buf bytes.Buffer
	if err := gcexportdata.Write(&buf, c.fset, p.Types); err != nil {
		return fmt.Errorf("write export data for %s: %w", p.ID, err)
	}
	path, err := c.writeFile(buf.Bytes(), ".a")
	if err != nil {
		return err
	}
	p.ExportFile = path
	return nil
}

func toPackagesErrors(fset *token.FileSet, err error) []packages.Error {
	var (
		list    scanner.ErrorList
		typeErr types.Error
	)
	switch {
	case errors.As(err, &list):
		errs := make([]packages.Error, 0, len(list))
		for _, e := range list {
			errs = append(errs, packages.Error{Pos: e.Pos.String(), Msg: e.Msg, Kind: packages.ParseError})
		}
		return errs
	case errors.As(err, &typeErr):
		return []packages.Error{{Pos: fset.Position(typeErr.Pos).String(), Msg: typeErr.Msg, Kind: packages.TypeError}}
	default:
		return []packages.Error{{Msg: err.Error(), Kind: packages.UnknownError}}
	}
}

// stripCgo は `import "C"` を含む f を cgo なしで型検査できる形に書き換え、書き換えたら true を返す。
// TinyGo の cgo は gc の cgo ツールでは処理できないので、C の宣言は再現せず次のように近似する。
// 対象は TinyGo 側の依存パッケージだけで、kandogo 自身のコードは cgo を使わない前提。
// シグネチャや型宣言、`var x C.T` など型の位置に現れる C の型は扱わない。
//   - C.xxx を参照する関数は、シグネチャを保ったまま本体を panic にする
//   - 定数・変数の値に現れる C.xxx は 0 にする
func stripCgo(fset *token.FileSet, f *ast.File) bool {
	if !removeImport(fset, f, "C") {
		return false
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Body != nil && refersToC(d.Body) {
				d.Body = &ast.BlockStmt{List: []ast.Stmt{&ast.ExprStmt{X: &ast.CallExpr{
					Fun:  ast.NewIdent("panic"),
					Args: []ast.Expr{&ast.BasicLit{Kind: token.STRING, Value: `"cgo"`}},
				}}}}
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				vs, ok := s.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, v := range vs.Values {
					if refersToC(v) {
						vs.Values[i] = &ast.BasicLit{Kind: token.INT, Value: "0"}
					}
				}
			}
		}
	}

	// 関数本体を消したことで未使用になった import を消す。
	for _, imp := range append([]*ast.ImportSpec(nil), f.Imports...) {
		path := strings.Trim(imp.Path.Value, `"`)
		name := ""
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name != "_" && name != "." && !astutil.UsesImport(f, path) {
			astutil.DeleteNamedImport(fset, f, name, path)
		}
	}
	return true
}

func removeImport(fset *token.FileSet, f *ast.File, path string) bool {
	for _, imp := range f.Imports {
		if strings.Trim(imp.Path.Value, `"`) == path {
			return astutil.DeleteImport(fset, f, path)
		}
	}
	return false
}

func refersToC(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "C" {
				found = true
			}
		}
		return !found
	})
	return found
}

func (c *checker) writeGoFile(f *ast.File, orig string) (string, error) {
	var buf bytes.Buffer
	if err := format.Node(&buf, c.fset, f); err != nil {
		return "", fmt.Errorf("format %s: %w", orig, err)
	}
	return c.writeFile(buf.Bytes(), "_"+filepath.Base(orig))
}

// writeFile は内容のハッシュをファイル名にするので、同じ内容なら書き直さない。
func (c *checker) writeFile(data []byte, suffix string) (string, error) {
	sum := sha256.Sum256(data)
	path := filepath.Join(c.cacheDir, hex.EncodeToString(sum[:])+suffix)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	tmp, err := os.CreateTemp(c.cacheDir, "tmp-*")
	if err != nil {
		return "", err
	}
	_, writeErr := tmp.Write(data)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		_ = os.Remove(tmp.Name())
		return "", err
	}
	return path, os.Rename(tmp.Name(), path)
}

type importerFunc func(path string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }
