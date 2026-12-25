package engine

import (
	"context"
	"testing"

	"github.com/hxmbl/starpoint/internal/model"
	"github.com/hxmbl/starpoint/internal/provider"
	"github.com/hxmbl/starpoint/internal/providers/brew"
	"github.com/hxmbl/starpoint/internal/testsupport"
)

// TestUpdateEmitsProviderProgressEvents checks the progress events Update
// emits while it runs: one start per provider call and one done per call, in
// order, so a progress display can track the operation.
func TestUpdateEmitsProviderProgressEvents(t *testing.T) {
	f := newFixture(t, "schema = 1\n\n[[package]]\nname = \"ripgrep\"\nprovider = \"brew\"\n")
	f.brew.With(model.Installation{Name: "ripgrep", Version: "14.1.0"})

	var events []Progress
	opts := Options{NoConfirm: true, Progress: func(ev Progress) { events = append(events, ev) }}
	if _, err := f.eng.Update(context.Background(), f.doc, opts); err != nil {
		t.Fatalf("update: %v", err)
	}
	if len(f.brew.UpdateCalls) != 1 {
		t.Fatalf("the package should have been updated once, got %d", len(f.brew.UpdateCalls))
	}
	if len(events) != 2 {
		t.Fatalf("expected a start and a done event, got %v", events)
	}
	want := []struct {
		kind     ProgressKind
		provider string
		pkg      string
	}{
		{ProgressProviderStart, brew.Name, "ripgrep"},
		{ProgressPackageDone, brew.Name, "ripgrep"},
	}
	for i, w := range want {
		ev := events[i]
		if ev.Kind != w.kind || ev.Provider.Name() != w.provider || ev.Package != w.pkg {
			t.Errorf("event %d: kind %v provider %q package %q, want kind %v provider %q package %q",
				i, ev.Kind, ev.Provider.Name(), ev.Package, w.kind, w.provider, w.pkg)
		}
	}
}

// Some provider commands can exit successfully without a usable post-check.
// Neither the progress feed nor the result may claim an update in that case.
func TestUpdateDoesNotClaimAnUnverifiedOutcome(t *testing.T) {
	f := newFixture(t, "schema = 1\n\n[[package]]\nname = \"ripgrep\"\nprovider = \"brew\"\n")
	f.brew.With(model.Installation{Name: "ripgrep", Version: "14.1.0"})
	f.eng.reg.Register(unverifiedUpdate{Provider: f.brew})
	var events []Progress
	res, err := f.eng.Update(context.Background(), f.doc, Options{Progress: func(ev Progress) {
		events = append(events, ev)
	}})
	if err == nil || len(res.Applied) != 0 || len(events) != 2 || events[1].Err == nil || events[1].Unchanged {
		t.Fatalf("unverified update looked successful: events=%+v actions=%+v error=%v", events, res.Applied, err)
	}
}

type unverifiedUpdate struct{ provider.Provider }

func (unverifiedUpdate) Update(context.Context, model.Package) (*model.Installation, error) {
	return nil, nil
}

func TestApprovedPinMoveRequiresAVerifiedNewerInstalledVersion(t *testing.T) {
	for _, tc := range []struct {
		name, version string
		missing       bool
	}{
		{name: "missing post-check", missing: true},
		{name: "same version", version: "1.2.0"},
		{name: "older version", version: "1.1.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, "schema = 1\n[[package]]\nname = \"ruff\"\nprovider = \"uv\"\nversion = \"1.2.0\"\n")
			f.uv.With(model.Installation{Name: "ruff", Version: "1.2.0"})
			f.uv.Latest = map[string]string{"ruff": "1.3.0"}
			pr := pinUpdateResult{FakeProvider: f.uv}
			if !tc.missing {
				pr.result = &model.Installation{Name: "ruff", Version: tc.version}
			}
			f.eng.reg.Register(pr)
			before := f.configBody()
			var events []Progress
			res, err := f.eng.Update(context.Background(), f.doc, Options{
				UpdatePinned: map[string]bool{"ruff": true},
				Progress:     func(ev Progress) { events = append(events, ev) },
			})
			if err == nil || res.ConfigChanged || len(res.Applied) != 0 || len(events) != 2 || events[1].Err == nil {
				t.Fatalf("unverified pin move looked successful: events=%+v result=%+v error=%v", events, res, err)
			}
			if f.configBody() != before {
				t.Fatalf("pin must stay unchanged:\n%s", f.configBody())
			}
		})
	}
}

type pinUpdateResult struct {
	*testsupport.FakeProvider
	result *model.Installation
}

func (p pinUpdateResult) Update(context.Context, model.Package) (*model.Installation, error) {
	return p.result, nil
}
