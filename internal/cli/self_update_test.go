package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	osexec "os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/hxmbl/starpoint/internal/model"
	"github.com/hxmbl/starpoint/internal/providers/brew"
	"github.com/hxmbl/starpoint/internal/providers/golang"
	"github.com/hxmbl/starpoint/internal/testsupport"
)

const (
	selfBrewFormula = "hxmbl/tap/starpoint"
	selfGoTarget    = "github.com/hxmbl/starpoint/cmd/str@latest"
)

// Build a real, versioned executable from a tiny offline Go proxy. The fixture
// exercises embedded build info without depending on a published release or
// network, and every update below still runs against fake package managers.
func versionedGoFixture(t *testing.T) []byte {
	t.Helper()
	const module = "github.com/hxmbl/starpoint"
	const version = "v1.2.3"
	const mod = "module " + module + "\n\ngo 1.23\n"
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, data := range map[string]string{"go.mod": mod, "cmd/str/main.go": "package main\nfunc main() {}\n"} {
		f, err := z.Create(module + "@" + version + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	proxy := filepath.Join(root, "proxy")
	for ext, data := range map[string]string{version + ".mod": mod, version + ".zip": buf.String(), version + ".info": `{"Version":"v1.2.3"}`, "list": version + "\n"} {
		testsupport.WriteFile(t, filepath.Join(proxy, module, "@v", ext), data)
	}
	bin := filepath.Join(root, "bin")
	goTool, err := osexec.LookPath("go")
	if err != nil {
		t.Skipf("go tool not on PATH: %v", err)
	}
	cmd := osexec.CommandContext(t.Context(), goTool, "install", module+"/cmd/str@"+version)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOBIN="+bin, "GOMODCACHE="+filepath.Join(root, "modcache"),
		"GOPROXY="+(&url.URL{Scheme: "file", Path: proxy}).String(), "GOSUMDB=off", "GOENV=off", "GOFLAGS=-modcacherw", "GONOPROXY=", "GOPRIVATE=", "GOTOOLCHAIN=local", "GO111MODULE=on",
		"GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH, "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build the Go install fixture: %v\n%s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(bin, "str"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestUpdateSelfVerifiesRunningCopy(t *testing.T) {
	versioned := versionedGoFixture(t)
	for _, tc := range []struct {
		name, running, onPATH, wantProvider, wantError string
		brewUnavailable, goUnavailable, conflict       bool
	}{
		{name: "sole Homebrew copy", running: "brew", goUnavailable: true, wantProvider: brew.Name},
		{name: "sole Go copy", running: "go", brewUnavailable: true, wantProvider: golang.Name},
		{name: "Brew running with Go first on PATH", running: "brew link", onPATH: "go", wantProvider: brew.Name},
		{name: "Go running with Brew first on PATH", running: "go", onPATH: "brew link", wantProvider: golang.Name},
		{name: "unmanaged copy with Brew first on PATH", running: "manual", onPATH: "brew link", wantError: "no supported provider"},
		{name: "same versioned binary outside current GOBIN", running: "other go", onPATH: "go", wantError: "no supported provider"},
		{name: "old keg is not what brew upgrades", running: "old keg", onPATH: "brew link", wantError: "not in the active"},
		{name: "two providers claim the exact same file", running: "brew", conflict: true, wantError: "ambiguous provider ownership"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, "schema = 1\n")
			paths, runner := selfUpdateFixtures(t, h, versioned, tc.conflict)
			if tc.brewUnavailable {
				delete(runner.Path, "brew")
			}
			if tc.goUnavailable {
				delete(runner.Path, "go")
			}
			h.env.executable = func() (string, error) { return paths[tc.running], nil }
			h.setLocator(map[string]string{"str": paths[tc.onPATH]})
			if tc.wantError != "" {
				// A refusal must come before any managed package update, too.
				testsupport.WriteFile(t, h.config, "schema = 1\n[[package]]\nname = 'ruff'\nprovider = 'uv'\n")
				h.uv.With(model.Installation{Name: "ruff", Version: "0.1.0"})
				for _, args := range [][]string{{"update", "--self", "--dry-run"}, {"update", "--self"}} {
					code, _, stderr := h.run(args...)
					if code == 0 || !strings.Contains(stderr, tc.wantError) || !strings.Contains(stderr, "manually") {
						t.Fatalf("wanted actionable refusal %q, exit=%d, stderr=%q", tc.wantError, code, stderr)
					}
				}
				if h.asked() || len(h.uv.UpdateCalls) != 0 {
					t.Fatal("refusal must happen before confirmation and managed updates")
				}
				assertSelfCommands(t, runner, "")
				return
			}
			resolved, err := filepath.EvalSymlinks(paths[tc.running])
			if err != nil {
				t.Fatal(err)
			}
			command := "install " + selfGoTarget
			if tc.wantProvider == brew.Name {
				command = "upgrade --formula " + selfBrewFormula
			}
			for _, jsonMode := range []bool{false, true} {
				args := []string{"update", "--self", "--dry-run"}
				if jsonMode {
					args = append([]string{"--json"}, args...)
				}
				out := h.mustRun(args...)
				if jsonMode && !json.Valid([]byte(out)) {
					t.Fatalf("expected one JSON document, got %q", out)
				}
				for _, want := range []string{"Starpoint itself", tc.wantProvider, command, resolved} {
					if !strings.Contains(out, want) {
						t.Fatalf("dry run missing %q: %s", want, out)
					}
				}
			}
			if h.asked() {
				t.Fatal("dry run asked for confirmation")
			}
			assertSelfCommands(t, runner, "")
			h.ask(false)
			confirmation := h.mustRun("update", "--self")
			if !strings.Contains(confirmation, command) || !strings.Contains(confirmation, resolved) || !strings.Contains(confirmation, "Nothing was changed") {
				t.Fatalf("confirmation didn't identify the exact copy and command: %s", confirmation)
			}
			assertSelfCommands(t, runner, "")
			h.ask(true)
			h.mustRun("update", "--self")
			assertSelfCommands(t, runner, tc.wantProvider)
		})
	}
}

func TestUpdateSelfChecksAgainAfterConfirmation(t *testing.T) {
	h := newHarness(t, "schema = 1\n")
	paths, runner := selfUpdateFixtures(t, h, nil, false)
	h.env.executable = func() (string, error) { return paths["brew link"], nil }
	code, _, _ := h.run("update", "--self", "--no-confirm")
	if code != ExitRefusedDestructive {
		t.Fatalf("unattended self-update without --allow-destructive exited %d", code)
	}
	assertSelfCommands(t, runner, "")
	h.env.Confirm = func(string) (bool, error) {
		runner.Set(filepath.Dir(filepath.Dir(paths["old keg"])), runner.Path["brew"], "--prefix", "--installed", selfBrewFormula)
		return true, nil
	}
	code, _, stderr := h.run("update", "--self")
	if code == 0 || !strings.Contains(stderr, "not in the active") {
		t.Fatalf("changed provider target wasn't refused: exit=%d, stderr=%q", code, stderr)
	}
	assertSelfCommands(t, runner, "")
}

func selfUpdateFixtures(t *testing.T, h *harness, versioned []byte, conflict bool) (map[string]string, *testsupport.FakeRunner) {
	t.Helper()
	root := t.TempDir()
	keg := filepath.Join(root, "Cellar", "starpoint", "1.1.0")
	oldKeg := filepath.Join(filepath.Dir(keg), "1.0.0")
	paths := map[string]string{
		"brew":      filepath.Join(keg, "bin", "str"),
		"brew link": filepath.Join(root, "brew", "bin", "str"),
		"old keg":   filepath.Join(oldKeg, "bin", "str"),
		"go":        filepath.Join(root, "go", "bin", "str"),
		"other go":  filepath.Join(root, "previous", "bin", "str"),
		"manual":    filepath.Join(root, "manual", "str"),
	}
	for _, name := range []string{"brew", "old keg", "go", "other go", "manual"} {
		var data string
		if name == "go" || name == "other go" || (name == "brew" && conflict) {
			data = string(versioned)
		}
		testsupport.WriteFile(t, paths[name], data)
		if err := os.Chmod(paths[name], 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{keg, oldKeg} {
		testsupport.WriteFile(t, filepath.Join(dir, "INSTALL_RECEIPT.json"), `{"source":{"tap":"hxmbl/tap"}}`)
	}
	if err := os.MkdirAll(filepath.Dir(paths["brew link"]), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(paths["brew"], paths["brew link"]); err != nil {
		t.Fatal(err)
	}
	opt := filepath.Join(root, "opt-starpoint")
	if err := os.Symlink(keg, opt); err != nil {
		t.Fatal(err)
	}
	runner := testsupport.NewFakeRunner().WithBin("brew").WithBin("go")
	runner.Set(opt, runner.Path["brew"], "--prefix", "--installed", selfBrewFormula)
	runner.Set("", runner.Path["brew"], "upgrade", "--formula", selfBrewFormula)
	goBin := filepath.Dir(paths["go"])
	if conflict {
		goBin = filepath.Dir(paths["brew"])
	}
	goEnv, err := json.Marshal(map[string]string{"GOBIN": goBin, "GOOS": runtime.GOOS, "GOHOSTOS": runtime.GOOS, "GOARCH": runtime.GOARCH, "GOHOSTARCH": runtime.GOARCH})
	if err != nil {
		t.Fatal(err)
	}
	runner.Set(string(goEnv), runner.Path["go"], "env", "-json", "GOBIN", "GOPATH", "GOOS", "GOARCH", "GOHOSTOS", "GOHOSTARCH")
	runner.Set("", runner.Path["go"], "install", selfGoTarget)
	h.env.Registry.Register(brew.New(runner))
	h.env.Registry.Register(golang.New(runner, h.home))
	return paths, runner
}

func assertSelfCommands(t *testing.T, runner *testsupport.FakeRunner, want string) {
	t.Helper()
	var mutating []string
	for _, c := range runner.Calls {
		if strings.Contains(c, " upgrade ") || strings.Contains(c, " install ") {
			mutating = append(mutating, c)
		}
	}
	var command string
	switch want {
	case brew.Name:
		command = testsupport.Key(runner.Path["brew"], "upgrade", "--formula", selfBrewFormula)
	case golang.Name:
		command = testsupport.Key(runner.Path["go"], "install", selfGoTarget)
	}
	if (command == "" && len(mutating) != 0) || (command != "" && (len(mutating) != 1 || mutating[0] != command)) {
		t.Fatalf("wanted only %q, mutating calls: %v", command, mutating)
	}
}
