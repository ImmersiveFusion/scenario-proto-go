// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

// Package decoder is the hand-written reference decoder for the baseline half
// of a scenario payload. It is the decoder a producer that sends real traffic
// calls, so it imports the baseline package only: never chaos, never payload.
// CI enforces that with a `go list -deps` check.
//
// DecodeBaselineStrict implements the refusal rule in scenario-proto's
// docs/specification.md, byte for byte. GraphDigest computes the Graph
// digest. A refused input never gets a digest.
package decoder

import (
	"errors"
	"fmt"

	baselinev1development "github.com/ImmersiveFusion/scenario-proto-go/baseline/v1development"
	"github.com/ImmersiveFusion/scenario-proto-go/internal/attrban"
	"github.com/ImmersiveFusion/scenario-proto-go/internal/jcs"
	"github.com/ImmersiveFusion/scenario-proto-go/internal/jsonstrict"
	"github.com/ImmersiveFusion/scenario-proto-go/internal/jsonvalues"
	"github.com/ImmersiveFusion/scenario-proto-go/internal/semantic"
	"github.com/ImmersiveFusion/scenario-proto-go/internal/strict"
	"github.com/ImmersiveFusion/scenario-proto-go/internal/wire"
	"github.com/ImmersiveFusion/scenario-proto-go/internal/yamlstrict"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// Format is the encoding of a payload.
type Format int

// The payload encodings.
const (
	FormatBinary Format = iota + 1
	FormatJSON
	FormatYAML
)

// String returns the format's manifest name.
func (f Format) String() string {
	switch f {
	case FormatBinary:
		return "binary"
	case FormatJSON:
		return "json"
	case FormatYAML:
		return "yaml"
	}
	return fmt.Sprintf("Format(%d)", int(f))
}

// ParseFormat reads a manifest format name: "binary", "json" or "yaml".
func ParseFormat(s string) (Format, error) {
	switch s {
	case "binary":
		return FormatBinary, nil
	case "json":
		return FormatJSON, nil
	case "yaml":
		return FormatYAML, nil
	}
	return 0, fmt.Errorf("decoder: unknown format %q", s)
}

// ErrRefused wraps every refusal. Use errors.Is(err, ErrRefused).
var ErrRefused = errors.New("decoder: payload refused")

// MaxInputSize is the largest input DecodeBaselineStrict reads, in bytes,
// in every format: 1 MiB.
const MaxInputSize = 1 << 20

// MaxDepth is the deepest message nesting it accepts; the payload is
// level 1.
const MaxDepth = semantic.MaxDepth

// ErrTooLarge is the refusal for an input above MaxInputSize.
var ErrTooLarge = errors.New("decoder: input is larger than 1 MiB")

// ErrNoBaseline is the refusal for a payload without a baseline graph.
var ErrNoBaseline = errors.New("decoder: the payload has no baseline graph")

// ErrFormat is returned for a Format value that is not one of the constants.
var ErrFormat = errors.New("decoder: unknown format")

func refuse(err error) error { return fmt.Errorf("%w: %w", ErrRefused, err) }

// DecodeBaselineStrict decodes the baseline half of a payload and refuses
// anything a strict baseline reader must not act on:
//   - binary: Payload field 3 (chaos) is accepted only once, as wire type 2
//     with length 0 (the two bytes 0x1a 0x00); any other form is refused;
//   - JSON: strict protojson (unknown fields are errors), after a pre-pass
//     that refuses duplicate keys; "chaos" is accepted only when absent or
//     exactly {};
//   - YAML: one UTF-8 document, no anchors, aliases, merge keys, explicit
//     tags or duplicate keys, plain scalars by the YAML 1.2 core schema; it is
//     converted to JSON and the JSON rule applies to those bytes;
//   - every format: unknown fields at any depth, and baseline attributes keyed
//     http.response.status_code, rpc.grpc.status_code, error.type,
//     exception.*, otel.status_code or otel.status_description.
//
// A payload without a baseline graph is refused in every format: Payload
// field 1 absent, or the "baseline" key absent or null. A present but empty
// graph is accepted.
//
// Every format also refuses: an input above MaxInputSize; messages nested
// deeper than MaxDepth; an enum value the schema does not define; an
// Operation.kind other than SERVER, CONSUMER or INTERNAL; a non-finite or
// negative requests_per_second; a negative, out-of-range or non-normalized
// Duration; key_strindex or string_value_strindex set anywhere; and an
// empty attribute key. JSON (and so YAML) also refuses a 64-bit integer
// written as a number above 2^53, a Duration string not in the one
// spelling, and bytes that are not standard padded base64.
//
// Every refusal wraps ErrRefused. A refused input returns a nil payload.
func DecodeBaselineStrict(b []byte, f Format) (*baselinev1development.BaselinePayload, error) {
	msg := &baselinev1development.BaselinePayload{}
	if len(b) > MaxInputSize {
		if f < FormatBinary || f > FormatYAML {
			return nil, fmt.Errorf("%w: %v", ErrFormat, f)
		}
		return nil, refuse(fmt.Errorf("%w (%d bytes)", ErrTooLarge, len(b)))
	}
	switch f {
	case FormatBinary:
		rest, err := wire.StripEmptyChaos(b)
		if err != nil {
			return nil, refuse(err)
		}
		if err := (proto.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(rest, msg); err != nil {
			return nil, refuse(err)
		}
	case FormatJSON:
		if err := decodeJSON(b, msg); err != nil {
			return nil, err
		}
	case FormatYAML:
		j, err := yamlstrict.ToJSON(b)
		if err != nil {
			return nil, refuse(err)
		}
		if err := decodeJSON(j, msg); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%w: %v", ErrFormat, f)
	}
	if err := strict.NoUnknown(msg.ProtoReflect()); err != nil {
		return nil, refuse(err)
	}
	if msg.GetBaseline() == nil {
		return nil, refuse(ErrNoBaseline)
	}
	if err := semantic.Check(msg.ProtoReflect()); err != nil {
		return nil, refuse(err)
	}
	if err := attrban.Check(msg.GetBaseline().ProtoReflect()); err != nil {
		return nil, refuse(err)
	}
	return msg, nil
}

func decodeJSON(b []byte, msg proto.Message) error {
	j, err := jsonstrict.Prepare(b)
	if err != nil {
		return refuse(err)
	}
	if err := jsonvalues.Check(j, msg.ProtoReflect().Descriptor()); err != nil {
		return refuse(err)
	}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(j, msg); err != nil {
		return refuse(err)
	}
	return nil
}

// digestJSON is the fixed protojson form the digest is taken over.
var digestJSON = protojson.MarshalOptions{
	UseProtoNames:   false,
	EmitUnpopulated: false,
	UseEnumNumbers:  false,
}

// GraphDigest returns the Graph digest: protojson with fixed options
// (UseProtoNames=false, EmitUnpopulated=false, UseEnumNumbers=false), then
// RFC 8785 JCS, then SHA-256, as lowercase hex.
//
// Call it only on a Graph from a payload DecodeBaselineStrict accepted. As a
// guard it refuses a nil Graph and a Graph that holds unknown fields.
func GraphDigest(g *baselinev1development.Graph) (string, error) {
	if g == nil {
		return "", errors.New("decoder: nil graph has no digest")
	}
	if err := strict.NoUnknown(g.ProtoReflect()); err != nil {
		return "", refuse(err)
	}
	j, err := digestJSON.Marshal(g)
	if err != nil {
		return "", err
	}
	return jcs.SHA256Hex(j)
}
