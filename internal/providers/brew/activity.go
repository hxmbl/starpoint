package brew

import (
	"context"
	"strings"

	"github.com/hxmbl/starpoint/internal/exec"
	"github.com/hxmbl/starpoint/internal/provider"
)

var _ provider.ActivityReporter = (*Provider)(nil)

// CurrentActivity reports a recognized Homebrew stage while an upgrade runs.
// It is polled concurrently with the process output reader.
func (p *Provider) CurrentActivity() string {
	if stage := p.activity.Load(); stage != nil {
		return *stage
	}
	return ""
}

func (p *Provider) runUpgrade(ctx context.Context, args []string) (exec.Result, error) {
	runner, ok := p.runner.(exec.LineRunner)
	if !ok {
		return p.runner.Run(ctx, "brew", args...)
	}
	defer p.activity.Store(nil)
	return runner.RunWithLines(ctx, func(line string) {
		if stage := brewStage(line); stage != "" {
			p.activity.Store(&stage)
		}
	}, "brew", args...)
}

// Only fixed labels reach the display. Homebrew output can include arbitrary
// compiler diagnostics, paths and escape codes; none is echoed here.
func brewStage(line string) string {
	heading, ok := strings.CutPrefix(line, "==> ")
	if !ok {
		return ""
	}
	switch {
	case strings.HasPrefix(heading, "Downloading "):
		return "downloading"
	case strings.HasPrefix(heading, "Fetching "):
		return "fetching"
	case strings.HasPrefix(heading, "Pouring "):
		return "installing from a bottle"
	case strings.HasPrefix(heading, "Installing "):
		return "installing"
	case strings.HasPrefix(heading, "./configure"), strings.HasPrefix(heading, "cmake ") && !strings.HasPrefix(heading, "cmake --build "):
		return "configuring a source build"
	case heading == "make", strings.HasPrefix(heading, "make "), strings.HasPrefix(heading, "cmake --build "), heading == "ninja", strings.HasPrefix(heading, "ninja "):
		return "running build commands"
	}
	return ""
}
