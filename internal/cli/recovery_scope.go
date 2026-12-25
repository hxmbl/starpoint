package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/hxmbl/starpoint/internal/config"
	"github.com/hxmbl/starpoint/internal/lock"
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

// configScopePaths returns the global and discovered project config paths that
// a command may read or write, deduped and sorted for stable lock ordering.
// Project candidates that do not exist and have no interrupted temp file are
// skipped so locking does not create .starpoint/locks directories in unrelated
// ancestors.
func configScopePaths(globalPath, workDir string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	add := func(path string) error {
		key, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		if seen[key] {
			return nil
		}
		seen[key] = true
		out = append(out, path)
		return nil
	}
	if err := add(globalPath); err != nil {
		return nil, err
	}
	for _, path := range config.ProjectPaths(workDir) {
		if _, err := os.Stat(path); err != nil {
			if _, tmpErr := os.Stat(path + ".tmp"); tmpErr != nil {
				continue
			}
		}
		if err := add(path); err != nil {
			return nil, err
		}
	}
	sort.Strings(out)
	return out, nil
}

// acquireConfigScopeLocks locks the global config and every project config in
// scope. Each lock is taken in that config's own .starpoint/locks directory so
// writers and recovery share the same lock even when they were started with
// different global configurations.
func acquireConfigScopeLocks(globalPath, workDir, operation string) (func(), error) {
	paths, err := configScopePaths(globalPath, workDir)
	if err != nil {
		return nil, err
	}
	var locks []*lock.Lock
	release := func() {
		for i := len(locks) - 1; i >= 0; i-- {
			_ = locks[i].Release()
		}
	}
	for _, path := range paths {
		m, err := lock.New(filepath.Join(filepath.Dir(path), ".starpoint", "locks"))
		if err != nil {
			release()
			return nil, err
		}
		l, err := m.AcquirePath(path, operation)
		if err != nil {
			release()
			return nil, err
		}
		locks = append(locks, l)
	}
	return release, nil
}

func reportPreserved(env *Env, ops []recovery.Operation) {
	for _, op := range ops {
		if !op.SoleCopy {
			fmt.Fprintf(env.Stdout, "Preserved %s: %s\n", op.Path, op.Reason)
		}
	}
	reportSoleCopies(env, recovery.SoleCopies(ops))
}
