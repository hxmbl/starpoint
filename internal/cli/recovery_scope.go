package cli

import (
	"fmt"
	"path/filepath"

	"github.com/hxmbl/starpoint/internal/config"
	"github.com/hxmbl/starpoint/internal/recovery"
)

// inspectInterrupted covers the same configuration paths used by a command,
// even when the committed file does not exist yet.
func inspectInterrupted(globalPath, workDir string) ([]recovery.Operation, error) {
	var ops []recovery.Operation
	seen := map[string]bool{}
	for _, path := range append([]string{globalPath}, config.ProjectPaths(workDir)...) {
		key, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		found, err := recovery.ForConfig(path).Detect()
		if err != nil {
			return nil, err
		}
		ops = append(ops, found...)
	}
	return ops, nil
}

func reportPreserved(env *Env, ops []recovery.Operation) {
	for _, op := range ops {
		if !op.SoleCopy {
			fmt.Fprintf(env.Stdout, "Preserved %s: %s\n", op.Path, op.Reason)
		}
	}
	reportSoleCopies(env, recovery.SoleCopies(ops))
}
