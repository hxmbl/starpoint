// Package model holds the core vocabulary of Starpoint: desired state (what the
// configuration asks for), current state (what providers report), the
// relationship between them, and the resulting plan.
//
// Everything in this package is provider-agnostic data. It deliberately keeps
// provider-specific fields (channel, args) as opaque hints rather than trying to
// flatten every package manager into one shape.
package model

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Scope describes where software is expected to live. It is a placement
// concept, not a provider concept: several providers can serve the same scope.
type Scope string

const (
	// ScopeGlobal is machine-wide and managed by an administrator-level provider
	// (for example /usr/bin/git from the operating system).
	ScopeGlobal Scope = "global"
	// ScopeUser is per-user and lives under the invoking user's home directory.
	ScopeUser Scope = "user"
	// ScopeProject is relative to the project directory Starpoint was run in.
	ScopeProject Scope = "project"
)

func (s Scope) String() string { return string(s) }

// Valid reports whether the scope is one Starpoint understands.
func (s Scope) Valid() bool {
	switch s {
	case ScopeGlobal, ScopeUser, ScopeProject:
		return true
	}
	return false
}

// Package is a single entry in the source-of-truth configuration: something the
// user wants to exist.
type Package struct {
	// Name is the software name as the owning provider knows it.
	Name string `toml:"name" json:"name"`
	// Version is an explicit version constraint. Empty means "any version the
	// provider currently offers". A non-empty value is a hard pin: Starpoint
	// will not move it and will report conflicts instead of silently rewriting it.
	Version string `toml:"version,omitempty" json:"version,omitempty"`
	// Provider is an explicit provider override. Empty means "let Starpoint
	// decide"; once decided, the resolved name is written back here.
	Provider string `toml:"provider,omitempty" json:"provider,omitempty"`
	// Scope is the desired placement. Empty means "unconstrained".
	Scope Scope `toml:"scope,omitempty" json:"scope,omitempty"`
	// Channel is an opaque provider-specific hint, e.g. a Homebrew cask name, a
	// Rust toolchain, or an npm tag. Starpoint stores and forwards it but does
	// not interpret it.
	Channel string `toml:"channel,omitempty" json:"channel,omitempty"`
	// Reason records why Starpoint chose this provider. Informational.
	Reason string `toml:"reason,omitempty" json:"reason,omitempty"`
	// Origin records which configuration file the entry came from. Not serialized.
	Origin Origin `toml:"-" json:"origin,omitempty"`
}

// Origin says which file a desired package came from.
type Origin struct {
	// Path is the configuration file the entry was read from.
	Path string `json:"path,omitempty"`
	// Project is true when the entry came from a project-local configuration.
	Project bool `json:"project,omitempty"`
}

func (p Package) Key() string { return p.Name }

// Describe renders a short human description used in doctor output.
func (p Package) Describe() string {
	var b strings.Builder
	b.WriteString(p.Name)
	if p.Version != "" {
		fmt.Fprintf(&b, "==%s", p.Version)
	}
	if p.Channel != "" {
		fmt.Fprintf(&b, " [%s]", p.Channel)
	}
	return b.String()
}

// Installation is an observed piece of software: something a provider says is
// present, and where.
type Installation struct {
	// Name is the provider's name for the software.
	Name string `json:"name"`
	// Version is the observed version string, verbatim from the provider.
	Version string `json:"version,omitempty"`
	// Path is the resolved executable or install location.
	Path string `json:"path,omitempty"`
	// Provider is the provider that owns this installation.
	Provider string `json:"provider"`
	// Scope is the observed placement.
	Scope Scope `json:"scope,omitempty"`
	// Channel is the provider-reported selector used when capturing an
	// installation as configuration. It is not part of the JSON envelope.
	Channel string `json:"-"`
	// Pinned reports whether the provider is holding this at an explicitly
	// requested version.
	Pinned bool `json:"pinned,omitempty"`
}

// Exists reports whether an installation record is present.
func (i *Installation) Exists() bool { return i != nil && i.Name != "" }

// Status is the verdict comparing desired state with current state.
type Status string

const (
	// StatusCorrect means the desired package is present via the desired
	// provider at an acceptable version.
	StatusCorrect Status = "correct"
	// StatusMissing means the desired package is not present anywhere.
	StatusMissing Status = "missing"
	// StatusProviderDiffers means the software exists, but a different provider
	// owns it than the configuration wants. This is a transition, not a plain
	// install: Starpoint must move it rather than install a second copy.
	StatusProviderDiffers Status = "provider-differs"
	// StatusVersionDiffers means the software is present through the right
	// provider but at a version that does not match an explicit pin.
	StatusVersionDiffers Status = "version-differs"
	// StatusUnpinnedConflict means the software is present through the desired
	// provider but the requested version cannot be enforced by that provider.
	StatusUnpinnedConflict Status = "version-unsatisfiable"
	// StatusUnmanaged means the software is on the machine but not in the
	// configuration. Nothing is wrong with it; Starpoint simply does not own
	// it, and "missing" would be the opposite of the truth.
	StatusUnmanaged Status = "unmanaged"
)

// Healthy reports whether the status needs no action.
func (s Status) Healthy() bool { return s == StatusCorrect }

// Resolution is the outcome of provider resolution for one package.
type Resolution struct {
	// Provider is the chosen provider name.
	Provider string `json:"provider"`
	// Reason explains the choice in one line.
	Reason string `json:"reason,omitempty"`
	// Confidence is high for a forced or catalog-backed choice, low when the
	// choice was a coin flip between equally plausible providers.
	Confidence Confidence `json:"confidence"`
	// Ambiguous is true when the choice was not decisive.
	Ambiguous bool `json:"ambiguous"`
	// Alternatives lists other plausible providers, best first. Used to ask the
	// user a useful question instead of a binary one.
	Alternatives []string `json:"alternatives,omitempty"`
	// Forced is true when the configuration pinned the provider explicitly.
	Forced bool `json:"forced,omitempty"`
}

// Confidence ranks how sure the resolver is.
type Confidence string

const (
	ConfidenceCertain  Confidence = "certain"
	ConfidenceHigh     Confidence = "high"
	ConfidenceLow      Confidence = "low"
	ConfidenceSpeculat Confidence = "speculative"
)

// State is the comparison of one desired package with the observed world.
type State struct {
	Package Package       `json:"package"`
	Res     Resolution    `json:"resolution"`
	Desired *Installation `json:"desired,omitempty"`
	Current *Installation `json:"current,omitempty"`
	// Elsewhere lists other providers that already have this software. It is
	// what turns "missing" into "provider-differs", and it is how Starpoint
	// avoids installing duplicates.
	Elsewhere []Installation `json:"elsewhere,omitempty"`
	Status    Status         `json:"status"`
	// Notes carries non-fatal observations worth surfacing.
	Notes []string `json:"notes,omitempty"`
}

// NeedsAction reports whether the state requires a change to converge.
func (s State) NeedsAction() bool { return !s.Status.Healthy() }

// Action is a single convergence step.
type Action string

const (
	ActionInstall   Action = "install"
	ActionRemove    Action = "remove"
	ActionUpdate    Action = "update"
	ActionAdopt     Action = "adopt"
	ActionRelocate  Action = "relocate"
	ActionRecord    Action = "record"
	ActionReinstall Action = "reinstall"
)

// Plan is the ordered set of changes needed to converge current state onto the
// configuration, plus everything that was observed but needs no action.
type Plan struct {
	States  []State         `json:"states"`
	Actions []PlannedAction `json:"actions"`
	// Transitions are the provider moves among the actions, promoted to
	// first-class records because they are the one operation that touches two
	// providers at once and can therefore leave the machine mid-way.
	Transitions []Transition `json:"transitions,omitempty"`
	// Warnings are conditions Starpoint will not resolve on its own.
	Warnings []Warning `json:"warnings,omitempty"`
	// DryRun records whether the plan was produced without applying it.
	DryRun bool `json:"dry_run"`
}

// Empty reports whether there is nothing to do.
func (p Plan) Empty() bool { return len(p.Actions) == 0 }

// PlannedAction is an action together with the state that produced it and
// whether applying it would change the configuration.
type PlannedAction struct {
	Action Action `json:"action"`
	State  State  `json:"state"`
	// ConfigChange describes the edit Starpoint intends to persist. Nil means
	// the action leaves the configuration alone.
	ConfigChange *ConfigEdit `json:"config_change,omitempty"`
	// Transition is the provider move this action performs, when it is one.
	Transition *Transition `json:"transition,omitempty"`
	Note       string      `json:"note,omitempty"`

	// Outcome is what became of the action. Empty means the engine that
	// produced it predates outcomes; reporting treats it by dry-run mode.
	Outcome Outcome `json:"outcome,omitempty"`
	// Error is why a failed action failed.
	Error string `json:"error,omitempty"`
	// Changes are the provider and version moves this action brings about.
	Changes []ActionTransition `json:"changes,omitempty"`
	// ConfigChanges are the configuration entries this action edits.
	ConfigChanges []ConfigChange `json:"config_changes,omitempty"`
	// Effects are the concrete changes to the machine, observed when the
	// action ran or predicted when it is a plan.
	Effects []Effect `json:"effects,omitempty"`
	// Warnings are conditions that concern this action specifically.
	Warnings []Warning `json:"warnings,omitempty"`
}

// ConfigEdit describes a pending mutation of the source of truth. Starpoint
// applies these as part of a successful convergence, never speculatively.
type ConfigEdit struct {
	// File is the configuration path to edit.
	File string `json:"file"`
	// Upsert is the entry to write or replace, keyed by name.
	Upsert *Package `json:"upsert,omitempty"`
	// Remove deletes the named entry from the file.
	Remove string `json:"remove,omitempty"`
}

// Severity classifies a warning.
type Severity string

const (
	SeverityInfo  Severity = "info"
	SeverityWarn  Severity = "warning"
	SeverityError Severity = "error"
)

// Warning is a condition the user should know about that is not itself an
// action Starpoint will take.
type Warning struct {
	Severity Severity `json:"severity"`
	// Code is a stable identifier for the condition, so a consumer can act on
	// a warning without matching its message. See the Warn* constants.
	Code     string `json:"code,omitempty"`
	Package  string `json:"package,omitempty"`
	Provider string `json:"provider,omitempty"`
	Message  string `json:"message"`
}

func (w Warning) String() string {
	scope := w.Package
	if scope == "" {
		scope = "starpoint"
	}
	return fmt.Sprintf("%s: %s: %s", w.Severity, scope, w.Message)
}

// Version matches reports whether an observed version satisfies an explicit
// configuration pin. Comparison is textual on purpose: package managers version
// their software differently and Starpoint must not invent a lowest common
// denominator ordering. Exact pins must be exact; "latest"-style constraints are
// handled by the caller as unconstrained.
func VersionMatches(pin, observed string) bool {
	if pin == "" {
		return true
	}
	if observed == "" {
		return false
	}
	pin = strings.TrimSpace(pin)
	observed = strings.TrimSpace(observed)
	if pin == observed {
		return true
	}
	// Allow a leading "==" as commonly written in requirements files.
	pin = strings.TrimPrefix(pin, "==")
	pin = strings.TrimPrefix(pin, "=")
	return pin == observed
}

// SortStates orders states for stable output: by package name.
func SortStates(states []State) {
	sort.SliceStable(states, func(i, j int) bool {
		return states[i].Package.Name < states[j].Package.Name
	})
}

// ParseSpec reads a package written the way package managers write one:
// `name`, `name@version`, or `@scope/name@version`.
//
// The version is split at the *last* `@`, because an npm scope also starts with
// one. A leading `@` with nothing else is a scope, not an empty name with a
// version.
func ParseSpec(raw string) Package {
	pkg := Package{Name: raw}
	at := strings.LastIndex(raw, "@")
	if at <= 0 {
		// No version, or a scoped name like "@types/node" whose only @ is first.
		return pkg
	}
	name, version := raw[:at], raw[at+1:]
	if name == "" || version == "" {
		return pkg
	}
	pkg.Name = name
	pkg.Version = version
	return pkg
}

// HasExplicitVersion reports whether a name carries an inline version.
func HasExplicitVersion(raw string) bool {
	return ParseSpec(raw).Version != ""
}

// RawVersionSeparator is the character package managers use between a name and a
// version. It is a constant so the parser and the providers cannot drift.
const RawVersionSeparator = "@"

// Spec renders a package the way a user would type it. Providers that want the
// package-manager form are handed this rather than a reconstructed guess.
func (p Package) Spec() string {
	if p.Version == "" {
		return p.Name
	}
	return p.Name + RawVersionSeparator + p.Version
}

// CompareVersions orders two version strings: negative when a is older than b,
// zero when equal, positive when newer. Dotted (and dashed) segments are
// compared numerically when both are numbers and lexically otherwise, and a
// leading "v" is ignored, which is enough to tell "1.10" from "1.9" without
// pretending to implement every ecosystem's version grammar.
func CompareVersions(a, b string) int {
	split := func(v string) []string {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		return strings.FieldsFunc(v, func(r rune) bool { return r == '.' || r == '-' || r == '+' || r == '_' })
	}
	as, bs := split(a), split(b)
	for i := 0; i < len(as) || i < len(bs); i++ {
		var x, y string
		if i < len(as) {
			x = as[i]
		}
		if i < len(bs) {
			y = bs[i]
		}
		if x == y {
			continue
		}
		xn, xerr := strconv.Atoi(x)
		yn, yerr := strconv.Atoi(y)
		switch {
		case xerr == nil && yerr == nil:
			if xn != yn {
				if xn < yn {
					return -1
				}
				return 1
			}
		case x == "":
			return -1
		case y == "":
			return 1
		default:
			return strings.Compare(x, y)
		}
	}
	return 0
}

// PinConflict is a pinned package for which a newer version is available.
//
// The configuration is the source of truth, so the conflict is reported and
// the user decides; Starpoint never moves a pin on its own.
type PinConflict struct {
	Package   string `json:"package"`
	Provider  string `json:"provider"`
	Pinned    string `json:"pinned"`
	Available string `json:"available"`
	// Resolution is "kept" (the pin stands), "updated" (the user approved and
	// the pin was rewritten) or "pending" (a dry run, or not yet asked).
	Resolution string `json:"resolution"`
	// ConfigPath is the file whose pin was rewritten, when it was.
	ConfigPath string `json:"config_path,omitempty"`
}

// Warning codes. They are stable strings: a message can be reworded, a code
// cannot change meaning without a schema version increment.
const (
	// Configuration and availability.
	WarnDuplicateDeclaration = "duplicate-declaration"
	WarnProviderUnknown      = "provider-unknown"
	WarnProviderUnavailable  = "provider-unavailable"
	WarnProjectScopeUndecl   = "project-scope-undeclared"
	WarnOwnerUnavailable     = "owner-unavailable"
	WarnRecordedNotInstalled = "recorded-not-installed"
	WarnVerificationFailed   = "verification-failed"
	WarnToolchainMissing     = "toolchain-missing"
	WarnDiscoverFailed       = "discover-failed"
	WarnRequestedUnknown     = "requested-unknown"
	WarnProviderDrift        = "provider-drift"
	WarnPinKept              = "pin-kept"
	WarnPinConflict          = "pin-conflict"
	WarnUpdateUnsupported    = "update-unsupported"
	WarnNotInstalled         = "not-installed"
	WarnAlreadyCurrent       = "already-current"
	WarnVersionUnsatisfiable = "version-unsatisfiable"
	WarnTransitionIncomplete = "transition-incomplete"
	WarnTransitionLeftBehind = "transition-left-behind"
	WarnSharedExecutable     = "shared-executable"
	WarnDuplicateCopy        = "duplicate-copy"
	WarnShadowed             = "shadowed"
	WarnMissing              = "missing"
	WarnNotOnPath            = "not-on-path"
	WarnCommandRemoved       = "command-removed"
	WarnShellProfileChanged  = "shell-profile-changed"
	WarnElevated             = "running-elevated"
	WarnPermissionFixFailed  = "permission-fix-failed"
	WarnRootOwnedAfterDrop   = "root-owned-after-drop"
	WarnPrivilegeDropFailed  = "privilege-drop-failed"
	// WarnPruneSkipped names a prune candidate that was left alone: it lives
	// outside the home directory, or it is a package manager.
	WarnPruneSkipped = "prune-skipped"
	// WarnPipOutsideVirtualenv is a pip dependency install that runs outside
	// any virtualenv.
	WarnPipOutsideVirtualenv = "pip-outside-virtualenv"
)
