package brew

import (
	"context"
	"errors"
	"testing"

	"github.com/hxmbl/starpoint/internal/exec"
	"github.com/hxmbl/starpoint/internal/model"
	"github.com/hxmbl/starpoint/internal/testsupport"
)

type observedUpgrade struct {
	*testsupport.FakeRunner
	emit func(func(string))
	err  error
}

func (r observedUpgrade) RunWithLines(ctx context.Context, visit func(string), name string, args ...string) (exec.Result, error) {
	r.emit(visit)
	if r.err != nil {
		return exec.Result{}, r.err
	}
	return r.Run(ctx, name, args...)
}

func TestUpgradeActivityFollowsRecognizedOutputAndClears(t *testing.T) {
	for _, fail := range []bool{false, true} {
		fake := testsupport.NewFakeRunner().WithBin("brew")
		fake.Set("", "brew", "upgrade", "node")
		fake.Set("node 24.2\n", "brew", "list", "--versions", "node")
		var p *Provider
		runner := observedUpgrade{FakeRunner: fake, emit: func(visit func(string)) {
			for _, tc := range []struct{ line, want string }{
				{"other output", ""},
				{"==> Fetching node", "fetching"},
				{"==> ./configure --some-option", "configuring a source build"},
				{"==> make -j8", "running build commands"},
				{"compiler diagnostic with \x1b[2J", "running build commands"},
				{"==> Pouring node.bottle.tar.gz", "installing from a bottle"},
			} {
				visit(tc.line)
				if stage := p.CurrentActivity(); stage != tc.want {
					t.Errorf("output %q gave stage %q, want %q", tc.line, stage, tc.want)
				}
			}
		}}
		if fail {
			runner.err = context.Canceled
		}
		p = New(runner)
		inst, err := p.Update(context.Background(), model.Package{Name: "node"})
		if (fail && !errors.Is(err, context.Canceled)) || (!fail && (err != nil || inst == nil || inst.Version != "24.2")) {
			t.Fatalf("Update = %+v, %v; fail=%t", inst, err, fail)
		}
		if stage := p.CurrentActivity(); stage != "" {
			t.Fatalf("activity leaked after the upgrade: %q", stage)
		}
	}
}
