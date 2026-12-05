package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// testTarget make lint の既定の TARGET と同じボード
const testTarget = "xiao-rp2040"

const fixturePattern = "./testdata/blink"

// requireTinygo 実際の TinyGo を呼ぶテストを、-short か TinyGo がないときに飛ばす
func requireTinygo(t *testing.T) {
	t.Helper()

	if testing.Short() {
		t.Skip("skip: calls tinygo")
	}
	if _, err := exec.LookPath("tinygo"); err != nil {
		t.Skip("skip: tinygo not found")
	}
}

func TestRunWithoutTinygo(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		stdin string
	}{
		{name: "invalid request", stdin: "not json"},
		{name: "TINYGO_TARGET is not set", stdin: `{"env":["HOME=/home"]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var stdout bytes.Buffer
			if err := run(nil, strings.NewReader(tt.stdin), &stdout); err == nil {
				t.Errorf("run() error = nil, want failure")
			}
			if stdout.Len() != 0 {
				t.Errorf("run() wrote %q, want nothing on failure", stdout.String())
			}
		})
	}
}

func TestTinygoEnv(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		target      string
		needsTinygo bool
		wantFailed  bool
	}{
		{name: "TINYGO_TARGET is not set", wantFailed: true},
		{name: "unknown target fails", target: "no-such-board", needsTinygo: true, wantFailed: true},
		{name: "known target", target: testTarget, needsTinygo: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if tt.needsTinygo {
				requireTinygo(t)
			}
			env := os.Environ()
			if tt.target != "" {
				env = append(env, "TINYGO_TARGET="+tt.target)
			}

			got, err := tinygoEnv(env)
			if gotFailed := err != nil; gotFailed != tt.wantFailed {
				t.Fatalf("tinygoEnv() error = %v, want failure %v", err, tt.wantFailed)
			}
			if tt.wantFailed {
				return
			}
			if goroot := lookupEnv(got, "GOROOT"); !filepath.IsAbs(goroot) {
				t.Errorf("GOROOT = %q, want absolute path", goroot)
			}
			if flags := lookupEnv(got, "GOFLAGS"); !strings.Contains(flags, "tinygo") {
				t.Errorf("GOFLAGS = %q, want tinygo build tag", flags)
			}
		})
	}
}

func TestRun(t *testing.T) {
	t.Parallel()
	requireTinygo(t)

	fixture, err := filepath.Abs("testdata/blink/blink.go")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name         string
		noCache      bool
		overlay      map[string][]byte
		wantFailed   bool
		wantErrKinds []packages.ErrorKind
	}{
		{name: "package using machine"},
		{
			// int が 32bit の ARM でだけ起きる型エラーを、ホストの GOARCH に関係なく報告する
			name: "32bit overflow in root is reported",
			overlay: map[string][]byte{
				fixture: []byte("package blink\n\nvar Big int = 1 << 32\n"),
			},
			wantErrKinds: []packages.ErrorKind{packages.TypeError},
		},
		{name: "TINYGO_PACKAGES_DRIVER_CACHE is not set", noCache: true, wantFailed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			env := append(os.Environ(), "TINYGO_TARGET="+testTarget)
			if !tt.noCache {
				env = append(env, "TINYGO_PACKAGES_DRIVER_CACHE="+t.TempDir())
			}
			req, err := json.Marshal(packages.DriverRequest{Env: env, Overlay: tt.overlay})
			if err != nil {
				t.Fatal(err)
			}

			var stdout bytes.Buffer
			err = run([]string{fixturePattern}, bytes.NewReader(req), &stdout)
			if gotFailed := err != nil; gotFailed != tt.wantFailed {
				t.Fatalf("run() error = %v, want failure %v", err, tt.wantFailed)
			}
			if tt.wantFailed {
				return
			}
			root := decodeRoot(t, stdout.Bytes())
			if got := errorKinds(root.Errors); !slices.Equal(got, tt.wantErrKinds) {
				t.Errorf("root Errors = %+v, want kinds %v", root.Errors, tt.wantErrKinds)
			}
		})
	}
}

// decodeRoot run の出力を読み、ただ 1 つの root のパッケージを返す
// 依存も含めて全パッケージの export data を書き出したことも見る
func decodeRoot(t *testing.T, out []byte) *packages.Package {
	t.Helper()

	var resp packages.DriverResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Arch != "arm" || len(resp.Roots) != 1 {
		t.Fatalf("run() Arch = %q, Roots = %v, want arm and one root", resp.Arch, resp.Roots)
	}
	for _, p := range resp.Packages {
		if p.ID != "unsafe" && p.ExportFile == "" {
			t.Errorf("%s has no ExportFile", p.ID)
		}
	}
	i := slices.IndexFunc(resp.Packages, func(p *packages.Package) bool { return p.ID == resp.Roots[0] })
	if i < 0 {
		t.Fatalf("run() Packages has no root %s", resp.Roots[0])
	}
	return resp.Packages[i]
}
