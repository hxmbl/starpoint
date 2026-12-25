package brew

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hxmbl/starpoint/internal/provider"
	"github.com/hxmbl/starpoint/internal/providers/shell"
)

const starpointFormula = "hxmbl/tap/starpoint"

var _ provider.ExecutableUpdateProvider = (*Provider)(nil)

// PlanExecutableUpdate checks the receipt for the exact keg and requires the
// brew that will run the upgrade to resolve that same keg as its active one.
// A prefix's bin/str alone proves nothing: it may be a copy or a symlink to a
// different installation. An old keg is not the target of brew upgrade either.
func (p *Provider) PlanExecutableUpdate(ctx context.Context, resolved string) (*provider.ExecutableUpdate, error) {
	bin := filepath.Dir(resolved)
	keg := filepath.Dir(bin)
	if filepath.Base(resolved) != "str" || filepath.Base(bin) != "bin" || filepath.Base(filepath.Dir(keg)) != "starpoint" {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(keg, "INSTALL_RECEIPT.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the Homebrew keg receipt: %w", err)
	}
	var receipt struct {
		Source struct {
			Tap string `json:"tap"`
		} `json:"source"`
	}
	if err := json.Unmarshal(data, &receipt); err != nil || !strings.EqualFold(receipt.Source.Tap, "hxmbl/tap") {
		return nil, fmt.Errorf("the Homebrew keg receipt does not verify formula %s", starpointFormula)
	}

	tool, err := p.runner.LookPath("brew")
	if err != nil || !filepath.IsAbs(tool) {
		return nil, fmt.Errorf("put the brew that owns this keg on PATH")
	}
	res, err := p.runner.Run(ctx, tool, "--prefix", "--installed", starpointFormula)
	if err != nil || res.Failed() {
		return nil, fmt.Errorf("the selected brew did not confirm an active %s keg; check which brew is on PATH", starpointFormula)
	}
	prefix := strings.TrimSpace(res.Stdout)
	if !filepath.IsAbs(prefix) {
		return nil, fmt.Errorf("brew did not report an absolute prefix for %s", starpointFormula)
	}
	activeKeg, err := filepath.EvalSymlinks(prefix)
	if err != nil || activeKeg != keg {
		return nil, fmt.Errorf("the running executable is not in the active %s keg for this brew; run the current copy", starpointFormula)
	}

	args := []string{"upgrade", "--formula", starpointFormula}
	return &provider.ExecutableUpdate{
		Tool: tool,
		Args: args,
		Apply: func(ctx context.Context) error {
			res, err := p.runner.Run(ctx, tool, args...)
			if err != nil {
				return shell.Failure(p.Name(), "upgrade", "could not run brew upgrade", err)
			}
			if res.Failed() {
				return classify(p.Name(), "upgrade", res)
			}
			return nil
		},
	}, nil
}
