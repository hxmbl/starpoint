# Where everything lives

The [full code map](../MAP.md) traces a request from `cmd/str` through planning, execution and reporting. Start with the Go version in `go.mod` and `make build`. It writes `bin/str` and stamps `internal/cli.Version` from Git via linker flags. Builds without that override use the default value in [`internal/cli/cli.go`](../internal/cli/cli.go). `make run` starts that binary with your current environment; it does not isolate `HOME` for you.

| Area | First stop | What to check |
| --- | --- | --- |
| CLI and completions | [`internal/cli`](../internal/cli), [`completions`](../completions) | A new spelling, alias, flag or provider name goes into the Bash, Zsh and Fish completions; a test checks all three. |
| Plans, providers and updates | [`internal/engine`](../internal/engine), [`internal/resolve`](../internal/resolve), [`internal/providers`](../internal/providers) | [Provider ownership and self-update](providers/ownership.md) explains why locating a binary and proving who owns it are separate. |
| Managed TOML and recovery | [`internal/config`](../internal/config), [`internal/lock`](../internal/lock), [`internal/recovery`](../internal/recovery) | Use the existing write and recovery paths rather than reserializing a config directly. |
| Output and event records | [`internal/report`](../internal/report), [`internal/auditlog`](../internal/auditlog), [`internal/history`](../internal/history) | Read the [JSON versioning policy](json-schema.md#versioning-policy) for payload or stable code changes. The response's schema version is not the TOML schema. |

## Verify before shipping

`make check` runs formatting, vet and tests; `make lint` is separate and also runs in [CI](../.github/workflows/ci.yml). The errcheck exceptions in `.golangci.yml` distinguish best-effort cleanup from durability paths where failures must be handled. Don't turn a checked close or write on a durable path into a best-effort call.

For provider and privilege classification tests, script external commands with `internal/testsupport`. The real ownership and privilege-drop tests change filesystem owners and start processes under another account. Linux CI runs `TestAsRoot*` in the align, privdrop and CLI packages; leave those tests to that job during ordinary development. CI also vets and builds Linux and macOS on amd64 and arm64. The [tag workflow](../.github/workflows/release.yml) runs CI before publishing GoReleaser artifacts and updating the Homebrew tap.
