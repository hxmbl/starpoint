package golang

import (
	"context"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hxmbl/starpoint/internal/provider"
	"github.com/hxmbl/starpoint/internal/providers/shell"
)

const starpointModule = "github.com/hxmbl/starpoint"
const starpointCommand = starpointModule + "/cmd/str"

var _ provider.ExecutableUpdateProvider = (*Provider)(nil)

// PlanExecutableUpdate requires both Starpoint's versioned module build info
// and the exact destination of this Go tool's native install. Go has no
// separate installation receipt. A build from a checkout, a binary outside
// the destination, or a link out of the destination is not proof of ownership.
func (p *Provider) PlanExecutableUpdate(ctx context.Context, resolved string) (*provider.ExecutableUpdate, error) {
	if filepath.Base(resolved) != "str" {
		return nil, nil
	}
	info, err := buildinfo.ReadFile(resolved)
	if err != nil || info.Path != starpointCommand || info.Main.Path != starpointModule ||
		info.Main.Version == "" || info.Main.Version == "(devel)" || info.Main.Replace != nil {
		return nil, nil
	}

	tool, err := p.runner.LookPath("go")
	if err != nil || !filepath.IsAbs(tool) {
		return nil, nil
	}
	res, err := p.runner.Run(ctx, tool, "env", "-json", "GOBIN", "GOPATH", "GOOS", "GOARCH", "GOHOSTOS", "GOHOSTARCH")
	if err != nil || res.Failed() {
		return nil, fmt.Errorf("could not read the Go install destination from go env")
	}
	var env struct {
		GOBIN, GOPATH, GOOS, GOARCH, GOHOSTOS, GOHOSTARCH string
	}
	if err := json.Unmarshal([]byte(res.Stdout), &env); err != nil {
		return nil, fmt.Errorf("could not read the Go install destination: %w", err)
	}
	dir := env.GOBIN
	if dir == "" {
		if paths := filepath.SplitList(env.GOPATH); len(paths) > 0 && filepath.IsAbs(paths[0]) {
			dir = filepath.Join(paths[0], "bin")
		}
	}
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("go env did not report an absolute GOBIN or GOPATH")
	}
	// Canonicalize only the directory. go install replaces bin/str itself;
	// following a symlink named str would falsely claim its target instead.
	realDir, err := filepath.EvalSymlinks(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not resolve the Go bin directory: %w", err)
	}
	if filepath.Join(realDir, "str") != resolved {
		return nil, nil
	}
	if env.GOOS == "" || env.GOARCH == "" || env.GOOS != env.GOHOSTOS || env.GOARCH != env.GOHOSTARCH {
		return nil, errors.New("native install is not configured for Go; check GOOS and GOARCH")
	}

	args := []string{"install", starpointCommand + "@latest"}
	return &provider.ExecutableUpdate{
		Tool: tool,
		Args: args,
		Apply: func(ctx context.Context) error {
			res, err := p.runner.Run(ctx, tool, args...)
			if err != nil {
				return shell.Failure(p.Name(), "upgrade", "could not run go install", err)
			}
			if res.Failed() {
				return classify("upgrade", res)
			}
			return nil
		},
	}, nil
}
