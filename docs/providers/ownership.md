# Finding a binary does not prove provider ownership

Starpoint asks providers which software they own before falling back to path attribution. This keeps an executable such as `cargo`, owned by Rustup, separate from tools installed by `cargo install`. Registration order in `DefaultRegistry` matters when more than one provider can see the same executable. A new provider needs a way to report what it actually manages, not only a way to install things.

Self-update needs a stricter check. [`internal/cli/self_update.go`](../../internal/cli/self_update.go) plans an update only when a supported provider can prove that it owns the *running executable*. A package with the same name is not enough. Recheck the executable and provider after confirmation; don't change the update tool or target silently. [`self_update_test.go`](../../internal/cli/self_update_test.go) covers the original check and the recheck after confirmation without running a real update.
