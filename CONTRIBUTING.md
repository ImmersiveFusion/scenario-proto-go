# Contributing to scenario-proto-go

Thanks for your interest in scenario-proto-go, the Go bindings and reference
decoder for [scenario-proto](https://github.com/ImmersiveFusion/scenario-proto).
Bug reports, feature ideas, code and docs are all welcome.

A change to the format itself (a message, a field or a refusal rule) starts in
[scenario-proto](https://github.com/ImmersiveFusion/scenario-proto/blob/main/CONTRIBUTING.md),
not here. Generated code and `conformance/testdata/` are never edited by hand.

## Building from source

```sh
git clone --recurse-submodules https://github.com/ImmersiveFusion/scenario-proto-go.git
make test   # go test ./...
make ci     # everything CI runs
```

## Pull requests

1. Fork the repo and branch from `main`.
2. Keep changes focused: one logical change per pull request.
3. Run `make ci` before pushing.
4. **Sign every commit** (see below). One unsigned commit blocks the merge.
5. Open the pull request against `main` and describe what changed and why.

## Commit signing and branch rules

`main` requires a **verified signature on every commit**, so a single
unsigned commit anywhere in your branch blocks the merge even after the
change is approved. Commits made in the GitHub web editor are signed
automatically; commits pushed from your own machine are not, unless you have
set that up. If you already push over SSH, reuse that key:

```sh
git config --global gpg.format ssh
git config --global user.signingkey ~/.ssh/id_ed25519.pub
git config --global commit.gpgsign true
```

Then add that same public key to <https://github.com/settings/keys> a second
time as a **signing** key. `git log --show-signature -1` confirms it locally,
and every commit in the pull request should show a green **Verified** badge.

The rest of what `main` enforces: linear history (rebase onto `main`, do not
merge it into your branch), one approving review from a code owner who did not
push the latest change, all review threads resolved, a green `ci` check, and
squash or rebase merges only. A new push dismisses existing approvals, so
batch your review fixes into one push where you can.

The full version, including the GPG route, is in the
[organization contribution guide](https://github.com/ImmersiveFusion/.github/blob/main/CONTRIBUTING.md).

## Reporting issues

Open an issue. For bugs, include the module version, your Go
version, the input that shows the problem, and what you expected versus what
happened. Report a security problem privately, as the
[security policy](https://github.com/ImmersiveFusion/.github/blob/main/SECURITY.md)
describes, never in an issue.

## Code of conduct

Be decent. We follow the spirit of the
[Contributor Covenant](https://www.contributor-covenant.org/): no harassment,
assume good faith, keep it about the work.

## License

By contributing, you agree your contributions are licensed under the
repository's [Apache-2.0 license](LICENSE).
