package exec

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLineObserverJoinsChunksAndDropsOverlongLines(t *testing.T) {
	var got []string
	o := lineObserver{visit: func(line string) { got = append(got, line) }}
	for _, chunk := range []string{"fir", "st\r\n", strings.Repeat("x", 5000), "tail\nsecond\nunterminated"} {
		if n, err := o.Write([]byte(chunk)); n != len(chunk) || err != nil {
			t.Fatalf("write = %d, %v", n, err)
		}
	}
	if !slices.Equal(got, []string{"first", "second"}) {
		t.Fatalf("lines = %q", got)
	}
}

func TestRunWithLinesObservesBeforeExitAndKeepsDiagnostics(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires sh")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	gate := filepath.Join(t.TempDir(), "proceed")
	var got []string
	var gateErr error
	chosen := Chooser{Choose: func(context.Context) Runner { return RealRunner{} }}
	res, err := chosen.RunWithLines(ctx, func(line string) {
		got = append(got, line)
		if line == "started" {
			gateErr = os.WriteFile(gate, nil, 0o600)
		}
	}, "sh", "-c", `printf 'started\n'; while [ ! -f "$1" ]; do sleep 0.01; done; printf 'failed\n' >&2; exit 9`, "sh", gate)
	if err != nil || gateErr != nil || res.ExitCode != 9 || res.Stdout != "started\n" || res.Stderr != "failed\n" {
		t.Fatalf("result = %+v; err = %v; gate = %v", res, err, gateErr)
	}
	if !slices.Equal(got, []string{"started", "failed"}) {
		t.Fatalf("observed lines = %q", got)
	}
}
