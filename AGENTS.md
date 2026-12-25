# Working on Starpoint

Starpoint plans and delegates to the package managers already on the machine. Keep provider commands behind `internal/exec` and use `testsupport.FakeRunner`, not a real package manager, in tests. The TOML config is managed state; the JSON response and its refusal codes are a separate public contract. See [docs/MAP.md](docs/MAP.md) for both boundaries.

## Verify

Use the Go version in `go.mod`. For a small change, run `gofmt` on the changed Go files and test the owning package. For example, `go test ./internal/cli -run '^(TestUpdateSelfVerifiesRunningCopy|TestUpdateSelfChecksAgainAfterConfirmation)$'` exercises the self-update path without upgrading the local binary. For behavior changes run `make check`, `make lint` and `make build`; add `make test-race` for concurrency or runner changes. The [workflow notes](docs/MAP.md#verify-before-shipping) explain the Linux-only root suite. Don't run it with sudo in a normal session.

Be professionally curious: understand why the code is this way before changing it.
