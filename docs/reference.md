# Reference

The packages, the decoder API, the rules the decoder enforces, the
`scenario-conformance` command and the `make` targets of scenario-proto-go.
The format itself is defined in `scenario-proto`'s
[specification](https://github.com/ImmersiveFusion/scenario-proto/blob/main/docs/specification.md).

- [Packages](#packages)
- [Package decoder](#package-decoder)
- [The rules DecodeBaselineStrict enforces](#the-rules-decodebaselinestrict-enforces)
- [The graph digest](#the-graph-digest)
- [Package conformance](#package-conformance)
- [The scenario-conformance command](#the-scenario-conformance-command)
- [Make targets](#make-targets)

## Packages

| Package | Import path | Binary maturity | JSON maturity |
| --- | --- | --- | --- |
| baseline | `github.com/ImmersiveFusion/scenario-proto-go/baseline/v1development` | Development | Development |
| chaos | `github.com/ImmersiveFusion/scenario-proto-go/chaos/v1development` | Development | Development |
| payload | `github.com/ImmersiveFusion/scenario-proto-go/payload/v1development` | Development | Development |
| decoder | `github.com/ImmersiveFusion/scenario-proto-go/decoder` | Development | Development |
| conformance | `github.com/ImmersiveFusion/scenario-proto-go/conformance` | Development | Development |

- **baseline** is a system when it is healthy: services, operations, calls and
  traffic. It imports only OpenTelemetry protos and Google well-known types.
- **chaos** is the faults that break it. It imports baseline.
- **payload** is the merge of the two. It imports both.
- **decoder** is the hand-written reference decoder for the baseline half. It
  imports the baseline package only, never chaos or payload, and CI enforces
  that with a `go list -deps` allowlist.
- **conformance** embeds the golden vectors from `scenario-proto` (Go module
  downloads do not include submodule contents) and returns them through
  `conformance.Vectors()`.

OpenTelemetry types are not generated here. The OpenTelemetry imports map
onto
[`go.opentelemetry.io/proto/otlp`](https://pkg.go.dev/go.opentelemetry.io/proto/otlp),
whose version is pinned in `go.mod` and checked in CI against the
OpenTelemetry proto tag that `scenario-proto` pins.

## Package decoder

| Name | Kind | Meaning |
| --- | --- | --- |
| `DecodeBaselineStrict(b []byte, f Format) (*baselinev1development.BaselinePayload, error)` | func | Decodes the baseline half of a payload under the rules below. A refused input returns a nil payload and an error that wraps `ErrRefused`. |
| `GraphDigest(g *baselinev1development.Graph) (string, error)` | func | The graph digest, as lowercase hex. See [The graph digest](#the-graph-digest). |
| `Format` | type | The encoding of a payload. |
| `FormatBinary`, `FormatJSON`, `FormatYAML` | const | The three `Format` values. |
| `ParseFormat(s string) (Format, error)` | func | Reads `"binary"`, `"json"` or `"yaml"`. |
| `ErrRefused` | var | Wrapped by every refusal. Test with `errors.Is(err, decoder.ErrRefused)`. |
| `ErrTooLarge` | var | The refusal for an input above `MaxInputSize`. |
| `ErrNoBaseline` | var | The refusal for a payload without a baseline graph. |
| `ErrFormat` | var | Returned for a `Format` value that is not one of the constants. It is not a refusal. |
| `MaxInputSize` | const | The largest input read, in bytes: 1 MiB. |
| `MaxDepth` | const | The deepest message nesting accepted; the payload is level 1. |

## The rules DecodeBaselineStrict enforces

`DecodeBaselineStrict` implements the refusal rule in `scenario-proto`'s
specification:

- **binary:** Payload field 3 (chaos) is accepted only once, as wire type 2
  with length 0 (the two bytes `0x1a 0x00`). Any other form is refused.
- **JSON:** strict `protojson` (unknown fields are errors), after a pre-pass
  that refuses duplicate keys at any depth. `chaos` is accepted only when it is
  absent or exactly `{}`. `null`, `{"faults": []}` and every other
  empty-looking form are refused, so the baseline run has one spelling.
- **YAML:** UTF-8 with no byte order mark, one document, no anchors,
  aliases, merge keys, explicit tags (`!` included) or duplicate keys. Plain
  scalars resolve by the YAML 1.2 core schema only, here and not in the YAML
  library, so `2001-02-03` and `1_000` are strings and `010` is ten. It is
  converted to JSON and the JSON rule applies.
- **Every format:** the baseline graph is required (field 1, or a
  `baseline` that is not `null`). Unknown fields at any depth are refused, and
  so are baseline attributes keyed `http.response.status_code`,
  `rpc.grpc.status_code`, `error.type`, `exception.*`, `otel.status_code` or
  `otel.status_description` in the graph, resource, operation and call
  attribute lists. A key inside a kvlist value is data.
- **Values and limits** (`internal/semantic`, `internal/jsonvalues`): at
  most 1 MiB of input and 64 message levels; defined enum values, with
  `Operation.kind` SERVER, CONSUMER or INTERNAL; a finite, non-negative
  `requests_per_second`; Durations not negative, in range and normalized,
  and in JSON in the one spelling; a 64-bit integer as a JSON number at most
  2^53; standard padded base64; no `key_strindex` or
  `string_value_strindex`; no empty attribute key; no YAML directives.

## The graph digest

`GraphDigest` is `protojson` with fixed options (`UseProtoNames=false`,
`EmitUnpopulated=false`, `UseEnumNumbers=false`), then RFC 8785 JSON
Canonicalization (JCS), then SHA-256 as lowercase hex. Take a digest only of a
Graph from an accepted payload: a refused input never gets one. As a guard,
`GraphDigest` returns an error for a nil Graph and for a Graph that holds
unknown fields.

## Package conformance

| Name | Kind | Meaning |
| --- | --- | --- |
| `Vectors() ([]Vector, error)` | func | The embedded vectors, in manifest order. |
| `Load(fsys fs.FS) ([]Vector, error)` | func | Reads a conformance directory, such as `scenario-proto/conformance` through `os.DirFS`. Unknown manifest keys are refused. |
| `Vector` | type | One manifest entry (`Name`, `File`, `Format`, `Subject`, `Expect`, `Refusal`, `GraphSHA256`) and its input `Bytes`. Binary vectors are already decoded from hex. |
| `Expect` | type | The expected result per decoder: `GoBaselineStrict` and `CSharpDecodeStrict`. |
| `Accept`, `Refuse` | const | The expected results, `"accept"` and `"refuse"`. |
| `FormatJSON`, `FormatYAML`, `FormatBinary` | const | The vector formats, `"json"`, `"yaml"` and `"binary"`. |
| `ManifestFile` | const | `"manifest.json"`. |
| `ErrNoManifest`, `ErrManifest` | var | A directory with no manifest, and a manifest or vector of the wrong shape. |

## The scenario-conformance command

`cmd/scenario-conformance` runs a conformance directory through
`DecodeBaselineStrict` and computes `graph_sha256` for every vector it
accepts. It fails, and writes nothing, if any vector's result differs from
`expect.go_baseline_strict`. `scenario-proto`'s `make conformance-update`
runs it to fill the manifest.

```text
scenario-conformance [-manifest PATH] [-update | -check]
```

| Flag | Meaning |
| --- | --- |
| none | Read the embedded copy and print one line per vector: the name and `graph_sha256`. |
| `-manifest PATH` | Read this `manifest.json` and the vectors beside it instead of the embedded copy. The file must be named `manifest.json`. |
| `-update` | Rewrite `graph_sha256` in the manifest in place, leaving every other byte as it was. Needs `-manifest`. |
| `-check` | Fail if a committed `graph_sha256` differs. Cannot be combined with `-update`. |

From a clone of this repository with `scenario-proto` beside it:

```sh
go run ./cmd/scenario-conformance
go run ./cmd/scenario-conformance -manifest ../scenario-proto/conformance/manifest.json -update
go run ./cmd/scenario-conformance -manifest ../scenario-proto/conformance/manifest.json -check
```

## Make targets

Clone with `--recurse-submodules`, or run
`git submodule update --init --recursive` after cloning.

| Target | What it does |
| --- | --- |
| `make test` | `go test ./...` |
| `make regen` | Regenerate the bindings from the submodule. It installs pinned `buf` and `protoc-gen-go` into `./.tools` first. |
| `make drift` | Regenerate and fail on any difference. |
| `make sync-conformance` | Copy the submodule's `conformance/` into `conformance/testdata/`. |
| `make conformance-drift` | Fail if `conformance/testdata/` differs from the submodule's copy. |
| `make ci` | Everything CI runs: drift, conformance drift, the submodule, OpenTelemetry pin and dependency checks, gofmt, vet and tests. |
