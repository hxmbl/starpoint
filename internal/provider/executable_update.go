package provider

import "context"

// ExecutableUpdateProvider verifies ownership of the running Starpoint
// executable, and plans the provider operation that updates that copy. A nil
// plan and nil error mean the provider does not claim the resolved path. An
// error means the provider could not settle a possible claim, so the caller
// must not choose a different provider on the strength of an incomplete check.
type ExecutableUpdateProvider interface {
	PlanExecutableUpdate(ctx context.Context, resolved string) (*ExecutableUpdate, error)
}

// ExecutableUpdate is a verified, read-only self-update plan. Apply uses the
// same provider runner, executable and arguments as those shown in the plan.
type ExecutableUpdate struct {
	Tool  string
	Args  []string
	Apply func(context.Context) error
}
