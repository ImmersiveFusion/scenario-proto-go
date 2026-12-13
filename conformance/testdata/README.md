# Conformance vectors

These golden vectors pin the refusal rule and the graph digest in
[docs/specification.md](../docs/specification.md) across languages. This
directory is their only source: the Go and C# reference decoders are tested
against the same files.

## Layout

- `manifest.json` lists every vector and what each reference decoder must do
  with it. Nothing else in `vectors/` is allowed: an unlisted file fails
  `make conformance`.
- `vectors/` holds the inputs. JSON and YAML vectors are stored as is.
  Binary vectors are stored as lowercase hex text (`.binpb.hex`); a reader
  ignores ASCII whitespace and decodes the rest as hex.

## The manifest

```json
{
  "vectors": [
    {
      "name": "json-chaos-nonempty",
      "file": "vectors/json-chaos-nonempty.json",
      "format": "json",
      "subject": "payload",
      "expect": { "go_baseline_strict": "refuse", "csharp_decode_strict": "accept" },
      "refusal": "chaos present: the baseline reader runs the baseline case only",
      "graph_sha256": null
    }
  ]
}
```

| Key | Meaning |
| --- | --- |
| `name` | Lowercase letters, digits and dashes. Unique. |
| `file` | `vectors/<name>.json`, `vectors/<name>.yaml` or `vectors/<name>.binpb.hex`, matching `format`. |
| `format` | `json`, `yaml` or `binary`. |
| `subject` | The message the bytes encode. Always `payload` today. |
| `expect.go_baseline_strict` | What the Go reference decoder, `DecodeBaselineStrict`, must return: `accept` or `refuse`. It reads a Payload through `BaselinePayload` and refuses any chaos that is not empty. |
| `expect.csharp_decode_strict` | What the C# reference decoder, `PayloadDecoder.DecodeStrict` in the `IF.Scenario.Proto` NuGet package, must return. It decodes the full Payload and accepts valid chaos. |
| `refusal` | A short reason when any decoder refuses; `null` when both accept. It is for people: tests compare the result, not the text. |
| `graph_sha256` | The lowercase hex graph digest, or `null`. Never set on a vector that every decoder refuses, because the digest is computed only after a strict decode. |

## What the vectors cover

Every accept and refuse form in the refusal rule:

- **JSON:** the baseline graph absent and `null`; chaos absent,
  `"chaos": {}`, `"chaos": null`, `{"faults": []}`, `{"name": ""}`, an
  array, non-empty chaos, and a chaos holding only a graph pin; a duplicate
  key at the top level and nested; an unknown field at depth; each banned
  baseline attribute key (`http.response.status_code`,
  `rpc.grpc.status_code`, `error.type`, `exception.*`, and the span status
  keys `otel.status_code` and `otel.status_description`) across the
  operation, call, graph and resource attribute lists; and a banned key
  inside a kvlist value, which is data and accepted.
- **YAML:** chaos absent, `chaos: {}`, `chaos: null`, a bare `chaos:`,
  non-empty chaos, a bare `baseline:`, an anchor with an alias, a merge key,
  a duplicate key, a banned attribute key, an explicit `!!str` tag, the
  non-specific tag `!`, a second document, and three plain scalars that only
  the YAML 1.2 core schema reads right: `2001-02-03` and `2_001` are
  strings, and `010` is ten.
- **Binary:** field 1 absent; field 3 absent, zero-length once, zero-length
  twice, zero-length then non-empty, non-empty, two bytes that decode to an
  empty chaos, wire type 0 and wire type 5; an unknown field at depth and at
  the top level; a banned attribute key; and a truncated message.

And the value rules, spellings and limits, in the format where each is
plainest: a 64-bit integer as a JSON or YAML number at and above 2^53 and
as a string; each refused Duration spelling and a respelled one; message
nesting at 64 levels and at 65 in every format; a negative and a non-finite
`requests_per_second`; `Operation.kind` CLIENT, UNSPECIFIED and an unknown
number; Durations negative, not normalized and out of range; `key_strindex`,
`string_value_strindex` and an empty key; field 3 with an overlong tag or
length, as a group and as fixed64; a binary string that is not UTF-8; a JSON
byte order mark, bad UTF-8 and trailing content; `"chaos": { }`, an escaped
`chaos` key, a field set through both names, two oneof members; base64
unpadded and URL-safe; YAML directives, an empty input, every tag form
(`!local`, `!<uri>`, on a key, a mapping and a sequence), a quoted `<<`,
`0o` and `0x` integers, `.5`, `1.`, `+1.5`, `.inf` and `.nan`, and `yes`,
`on` and `0b101` as strings; and digest vectors for an empty graph, int64,
doubles (`1e21`, `-0`), bytes, an array value, and non-ASCII and escaped
strings.

The main example is a small, made-up graph: a storefront web service calling
an object store, with a chaos half in which the store fails.

## Tests

- `make conformance` validates the manifest (strict JSON, the shapes above,
  no orphans), runs a schema-free self-check of each vector (when it can see
  a refusal, the manifest must expect one), and checks that the vector files
  match `tools/checks/cmd/vectorgen`.
- CI in this repo runs the C# decoder against every vector (`dotnet test`
  of `csharp/`).
- CI in `scenario-proto-go` runs the Go decoder against the vectors in its
  pinned submodule, so a vector change that breaks Go fails the bump pull
  request before it can be tagged.

## Changing the vectors

1. Edit `tools/checks/cmd/vectorgen/main.go` and run `make conformance-vectors`.
2. Add or edit the entry in `manifest.json` by hand. The expectations are a
   reviewed decision, never generated.
3. Run `make conformance`.

## The graph digests

`graph_sha256` is set on every vector the Go baseline reader accepts, and
`null` on every other vector. That is enforced three times: `make
conformance` (tools/checks), the Go conformance test, and the C# one each
fail on a Go-accepted vector with no digest. The values come from the Go reference decoder:
`cmd/scenario-conformance` in `scenario-proto-go` decodes every vector,
fails if any result differs from `expect.go_baseline_strict`, and writes the
digest of each accepted graph. The C# tests then check the same values, so a
digest pins both languages to one answer. The same graph gives the same
digest in every format: the JSON, YAML and binary forms of the base graph
share one value.

A vector only the full reader accepts (non-empty chaos) keeps `null`: the
Go baseline reader refuses it, so it has no Go digest.

`make conformance-update` runs that command with `-update`, and the
`conformance` job of `build-check.yaml` runs `make conformance-digests-check`,
once `GO_DECODER_VERSION` in the `Makefile` names a released version of
`scenario-proto-go`. Until then the check is skipped with a message. Never
edit a digest by hand: a digest that no reference decoder produced pins
nothing.
