# Changelog

All notable changes to this module are recorded here. Versions follow the
`scenario-proto` tag they are generated from (see [RELEASING.md](RELEASING.md)).

## Unreleased

### Changed

- `v0.1.0` is retracted: it was tagged on the LICENSE-only commit, before
  the code landed. The first release is `v0.1.1`, generated from
  `scenario-proto` `0.1.1`.

### Added

- Repo scaffold, laid out like `opentelemetry-proto-go`: `go.mod` pinned to
  `go.opentelemetry.io/proto/otlp` v1.11.1, `buf.gen.yaml`, and a `Makefile`
  with `regen`, `drift`, `sync-conformance` and `conformance-drift`.
- `decoder`: the baseline reference decoder, `DecodeBaselineStrict`, and
  `GraphDigest` (protojson, RFC 8785 JCS, SHA-256).
- `conformance`: the embedded golden vectors, `conformance.Vectors()`.
- `cmd/scenario-conformance`: decodes every vector, checks its
  `expect.go_baseline_strict`, and prints, writes (`-update`) or checks
  (`-check`) `graph_sha256`. `scenario-proto`'s `make conformance-update`
  runs it.
- `internal/semantic` and `internal/jsonvalues`: the value rules, the
  JSON value spellings, and the 64-level and 1 MiB limits.
- `internal/`: the binary wire walker, the unknown-field and attribute-ban
  walkers, the JSON duplicate-key and chaos pre-pass, the strict YAML reader
  and the JCS canonicalizer, each with tests.
- CI (`build-check`): codegen and conformance drift, the submodule and OTel pin
  checks, the `go list -deps` allowlist, gofmt, vet and tests.
- `CODEOWNERS`, rulesets as code, and Renovate in submodule tag mode.
- Docs: a README quick start and a copy-and-paste example, and
  `docs/reference.md` for the decoder API, its rules, the `conformance`
  package, the `scenario-conformance` command and the `make` targets.
