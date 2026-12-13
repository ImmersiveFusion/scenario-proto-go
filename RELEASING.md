# Releasing scenario-proto-go

A release of this module is a Go tag, `vX.Y.Z`, on `main`. The Go module
proxy reads tags straight from GitHub and caches each version permanently, so
**a tag is the release**. There is no publish job and no workflow that creates
tags.

## Versions

- The `scenario-proto` repo tags strict `X.Y.Z` (no `v`).
- This repo releases `vX.Y.Z` for the `scenario-proto` tag `X.Y.Z` it pins.
  `versions.yaml` holds the next version, and `tools/checks/submodule.sh`
  fails CI unless it equals `v` plus the `.gitmodules` branch.
- `go.opentelemetry.io/proto/otlp` in `go.mod` moves only with the OTel proto
  tag that `scenario-proto` pins. `tools/checks/otel-pin.sh` fails CI when they
  differ.

## v0.1.0 is retracted

`v0.1.0` was tagged on the LICENSE-only commit, before the code landed, and
the Go module proxy cached it at once. A tag is never moved or deleted, so
`go.mod` retracts it and the first real release is `v0.1.1`.

To keep the one-to-one rule above, `scenario-proto` carries the tag `0.1.1` on
the same commit as its `0.1.0`, and this module pins `0.1.1` and releases
`v0.1.1`. The two `scenario-proto` tags hold the same format. From `0.1.1` on,
every release follows the steps below unchanged.

## The first scaffold PR (one time)

The scaffold commits `.gitmodules` without a gitlink, because `scenario-proto`
had no tag yet. The first real PR, pinned at `0.1.1` (see above):

1. Adds the submodule at the tag:
   `git submodule add -b 0.1.1 https://github.com/ImmersiveFusion/scenario-proto.git scenario-proto`,
   then `git -C scenario-proto checkout 0.1.1` and
   `git submodule update --init --recursive`. Check that `.gitmodules` still
   reads exactly as committed.
2. Runs `make regen` and `make sync-conformance`, and commits the generated
   packages (`baseline/`, `chaos/`, `payload/`) and `conformance/testdata/`.
3. Runs `go mod tidy` and `make ci` locally.

CI runs this PR, and a maintainer who did not push its last change reviews it.

## Each release

1. **The bump PR.** Renovate's `git-submodules` manager runs in tag mode (the
   `.gitmodules` branch is the current tag) and opens a PR moving the
   submodule to the newest `scenario-proto` tag. Renovate cannot regenerate
   code, so the PR **fails the drift check by design**.
2. **Regenerate.** A contributor with write access pushes the results of
   `make regen` and `make sync-conformance` to the PR branch, plus the `.gitmodules` branch and
   `versions.yaml` version for the new tag. CI runs normally on that push.
   No cross-repo credential is involved.
3. **Review and merge.** The `ci` check is green, which needs `drift`, `pins`,
   `deps` and `test` to pass. The code owner reviews the submodule bump. The generated code is
   proven by the drift check, not reviewed by hand. Squash-merge.
4. **Tag.** The maintainer creates the tag `vX.Y.Z` on GitHub on the merged
   `main` commit. A ruleset stops everyone but the maintainers from creating,
   moving or deleting a tag. Maintainers never move or delete one: the proxy
   has already cached it.
5. **Check.** `GOPROXY=https://proxy.golang.org go list -m github.com/ImmersiveFusion/scenario-proto-go@vX.Y.Z`
   returns the version.

## Rulesets

`.github/rulesets/` records the rules set on this repository. Change both
together. The files leave out who may bypass a rule.

- `main.json`: the `main` branch. PRs only, signed commits, linear history,
  code owner review, the latest push approved by someone other than its
  pusher, and the `ci` check.
- `release-tags.json`: only maintainers create, move or delete tags.

A maintainer approves a PR whose last change someone else pushed. Merge by
squash.

## Provenance

No SLSA level is claimed. Nothing on this path produces build provenance: the
Go proxy serves the tagged source, and consumers build it.
