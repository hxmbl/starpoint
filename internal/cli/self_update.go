package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hxmbl/starpoint/internal/model"
	"github.com/hxmbl/starpoint/internal/provider"
)

// selfUpdatePlan is deliberately separate from the managed package plan. Its
// provider must prove it owns the running executable, not just a package that
// happens to have the same name.
type selfUpdatePlan struct {
	path      string
	file      os.FileInfo
	provider  string
	operation *provider.ExecutableUpdate
}

func (e *Env) planSelfUpdate(ctx context.Context) (*selfUpdatePlan, error) {
	executable := e.executable
	if executable == nil {
		executable = os.Executable
	}
	exe, err := executable()
	if err != nil {
		return nil, fmt.Errorf("cannot find the running Starpoint executable; update it manually: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve the running Starpoint executable %q; update it manually: %w", exe, err)
	}
	file, err := os.Stat(resolved)
	if err != nil || !filepath.IsAbs(resolved) || !file.Mode().IsRegular() || file.Mode()&0o111 == 0 {
		return nil, fmt.Errorf("cannot verify the running Starpoint executable at %q; update it manually", resolved)
	}

	var claims []*selfUpdatePlan
	var failures []error
	for _, p := range e.registry().All() {
		verifier, ok := p.(provider.ExecutableUpdateProvider)
		if !ok {
			continue
		}
		op, err := verifier.PlanExecutableUpdate(ctx, resolved)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", p.Name(), err))
			continue
		}
		if op != nil {
			claims = append(claims, &selfUpdatePlan{path: resolved, file: file, provider: p.Name(), operation: op})
		}
	}
	if len(claims) > 1 {
		var names []string
		for _, claim := range claims {
			names = append(names, claim.provider)
		}
		return nil, fmt.Errorf("ambiguous provider ownership for Starpoint at %q (%s); update this copy manually", resolved, strings.Join(names, ", "))
	}
	if len(failures) > 0 {
		return nil, fmt.Errorf("could not verify provider ownership for Starpoint at %q: %w; update this copy manually", resolved, errors.Join(failures...))
	}
	if len(claims) == 0 {
		return nil, fmt.Errorf("no supported provider owns the running Starpoint executable at %q; run the copy installed by Homebrew or Go, or update this copy manually", resolved)
	}
	return claims[0], nil
}

func (p *selfUpdatePlan) detail() string {
	return fmt.Sprintf("verified executable %q; run %q %s", p.path, p.operation.Tool, strings.Join(p.operation.Args, " "))
}

func (p *selfUpdatePlan) action() model.PlannedAction {
	return model.PlannedAction{
		Action:  model.ActionUpdate,
		State:   model.State{Package: model.Package{Name: CommandName}, Res: model.Resolution{Provider: p.provider}},
		Outcome: model.OutcomePlanned,
		Note:    "Starpoint itself: " + p.detail(),
		Effects: []model.Effect{{
			Kind: model.EffectFile, Op: model.EffectReplace, Name: CommandName, Path: p.path,
			Provider: p.provider, Evidence: model.EvidencePlanned, Destructive: true,
		}},
	}
}

// verifySelfUpdate rechecks after any interaction or managed updates. Never
// substitute a different provider, tool, or executable for the approved plan.
func (e *Env) verifySelfUpdate(ctx context.Context, plan *selfUpdatePlan) error {
	current, err := e.planSelfUpdate(ctx)
	if err != nil {
		return err
	}
	if plan.provider != current.provider || plan.path != current.path || !os.SameFile(plan.file, current.file) ||
		plan.operation.Tool != current.operation.Tool || !slices.Equal(plan.operation.Args, current.operation.Args) {
		return fmt.Errorf("the verified Starpoint installation or update command changed; rerun 'str update --self --dry-run' before updating")
	}
	return nil
}
