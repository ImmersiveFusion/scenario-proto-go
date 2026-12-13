// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

package decoder

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	baselinev1development "github.com/ImmersiveFusion/scenario-proto-go/baseline/v1development"
	"github.com/ImmersiveFusion/scenario-proto-go/internal/jcs"
	commonv1 "go.opentelemetry.io/proto/otlp/common/v1"
	resourcev1 "go.opentelemetry.io/proto/otlp/resource/v1"
	tracev1 "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func attr(k, v string) *commonv1.KeyValue {
	return &commonv1.KeyValue{Key: k, Value: &commonv1.AnyValue{Value: &commonv1.AnyValue_StringValue{StringValue: v}}}
}

func sample(attrKey string) *baselinev1development.BaselinePayload {
	return &baselinev1development.BaselinePayload{
		Baseline: &baselinev1development.Graph{
			Name: "g",
			Services: []*baselinev1development.Service{{
				Id:       "api",
				Resource: &resourcev1.Resource{Attributes: []*commonv1.KeyValue{attr("service.name", "api")}},
				Operations: []*baselinev1development.Operation{{
					Id:         "get",
					Kind:       tracev1.Span_SPAN_KIND_SERVER,
					Attributes: []*commonv1.KeyValue{attr(attrKey, "x")},
				}},
			}},
		},
		Traffic: &baselinev1development.Traffic{RequestsPerSecond: 2},
	}
}

func marshal(t *testing.T, m proto.Message) []byte {
	t.Helper()
	b, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDecodeBinary(t *testing.T) {
	base := marshal(t, sample("http.route"))
	unknownDeep := marshal(t, sample("http.route"))
	// Field 99 inside the Graph: rebuild field 1 with an unknown field added.
	g := marshal(t, sample("http.route").GetBaseline())
	g = protowire.AppendVarint(protowire.AppendTag(g, 99, protowire.VarintType), 1)
	unknownDeep = protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), g)

	tests := []struct {
		name   string
		in     []byte
		accept bool
	}{
		{"baseline only", base, true},
		{"empty chaos", append(append([]byte{}, base...), 0x1a, 0x00), true},
		{"empty chaos twice", append(append([]byte{}, base...), 0x1a, 0x00, 0x1a, 0x00), false},
		{"non-empty chaos", append(append([]byte{}, base...), 0x1a, 0x02, 0x0a, 0x00), false},
		{"chaos as varint", append(append([]byte{}, base...), 0x18, 0x01), false},
		{"unknown top-level field", append(append([]byte{}, base...), 0xa0, 0x06, 0x01), false},
		{"unknown field in graph", unknownDeep, false},
		{"banned attribute", marshal(t, sample("error.type")), false},
		{"banned exception attribute", marshal(t, sample("exception.message")), false},
		{"malformed", []byte{0x0a, 0x05}, false},
		{"no baseline", marshal(t, &baselinev1development.BaselinePayload{Traffic: &baselinev1development.Traffic{RequestsPerSecond: 2}}), false},
		{"no baseline, empty chaos", []byte{0x1a, 0x00}, false},
		{"empty input", nil, false},
		{"empty baseline", []byte{0x0a, 0x00}, true},
		{"status attribute", marshal(t, sample("otel.status_code")), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DecodeBaselineStrict(tc.in, FormatBinary)
			check(t, got, err, tc.accept)
		})
	}
}

func TestDecodeJSONAndYAML(t *testing.T) {
	tests := []struct {
		name   string
		f      Format
		in     string
		accept bool
	}{
		{"json baseline", FormatJSON, `{"baseline":{"name":"g"},"traffic":{"requestsPerSecond":2}}`, true},
		{"json proto names", FormatJSON, `{"baseline":{"name":"g"},"traffic":{"requests_per_second":2}}`, true},
		{"json empty chaos", FormatJSON, `{"baseline":{"name":"g"},"chaos":{}}`, true},
		{"json null chaos", FormatJSON, `{"baseline":{"name":"g"},"chaos":null}`, false},
		{"json empty faults", FormatJSON, `{"baseline":{"name":"g"},"chaos":{"faults":[]}}`, false},
		{"json duplicate key", FormatJSON, `{"baseline":{"name":"g","name":"h"}}`, false},
		{"json same field two spellings", FormatJSON, `{"traffic":{"requestsPerSecond":1,"requests_per_second":2}}`, false},
		{"json unknown field", FormatJSON, `{"baseline":{"name":"g","colour":"red"}}`, false},
		{"json banned attribute", FormatJSON, `{"baseline":{"services":[{"id":"a","operations":[{"id":"o","attributes":[{"key":"rpc.grpc.status_code","value":{"intValue":"2"}}]}]}]}}`, false},
		{"json banned resource attribute", FormatJSON, `{"baseline":{"services":[{"id":"a","resource":{"attributes":[{"key":"http.response.status_code","value":{"intValue":"500"}}]}}]}}`, false},
		{"json top-level array", FormatJSON, `[]`, false},
		{"json no baseline", FormatJSON, `{"traffic":{"requestsPerSecond":2}}`, false},
		{"json null baseline", FormatJSON, `{"baseline":null,"traffic":{"requestsPerSecond":2}}`, false},
		{"json empty object", FormatJSON, `{}`, false},
		{"json empty baseline", FormatJSON, `{"baseline":{}}`, true},
		{"json not UTF-8", FormatJSON, "{\"baseline\":{\"name\":\"\xff\"}}", false},
		{"json status attribute", FormatJSON, `{"baseline":{"calls":[{"id":"c","attributes":[{"key":"otel.status_description","value":{"stringValue":"x"}}]}]}}`, false},
		{"json graph attribute", FormatJSON, `{"baseline":{"attributes":[{"key":"error.type","value":{"stringValue":"x"}}]}}`, false},
		{"json banned key inside a kvlist is data", FormatJSON, `{"baseline":{"attributes":[{"key":"app.labels","value":{"kvlistValue":{"values":[{"key":"error.type","value":{"stringValue":"x"}}]}}}]}}`, true},
		{"yaml baseline", FormatYAML, "baseline:\n  name: g\ntraffic:\n  requestsPerSecond: 2\n", true},
		{"yaml empty chaos", FormatYAML, "baseline:\n  name: g\nchaos: {}\n", true},
		{"yaml null chaos", FormatYAML, "baseline:\n  name: g\nchaos:\n", false},
		{"yaml anchor", FormatYAML, "baseline: &b\n  name: g\n", false},
		{"yaml duplicate key", FormatYAML, "baseline:\n  name: g\n  name: h\n", false},
		{"yaml unknown field", FormatYAML, "baseline:\n  colour: red\n", false},
		{"yaml no baseline", FormatYAML, "traffic:\n  requestsPerSecond: 2\n", false},
		{"yaml bare baseline", FormatYAML, "baseline:\ntraffic:\n  requestsPerSecond: 2\n", false},
		{"yaml explicit tag", FormatYAML, "baseline:\n  name: !!str g\n", false},
		{"yaml date is a string", FormatYAML, "baseline:\n  name: 2001-02-03\n", true},
		{"yaml two documents", FormatYAML, "baseline:\n  name: g\n---\n{}\n", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DecodeBaselineStrict([]byte(tc.in), tc.f)
			check(t, got, err, tc.accept)
		})
	}
}

func check(t *testing.T, got *baselinev1development.BaselinePayload, err error, accept bool) {
	t.Helper()
	if accept {
		if err != nil {
			t.Fatalf("refused: %v", err)
		}
		if got == nil {
			t.Fatal("accepted with a nil payload")
		}
		return
	}
	if !errors.Is(err, ErrRefused) {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if got != nil {
		t.Fatal("refused input returned a payload")
	}
}

// TestValues covers the value rules and limits, in the format where each is
// easiest to spell.
func TestValues(t *testing.T) {
	op := func(kind string) string {
		return `{"baseline":{"services":[{"id":"a","operations":[{"id":"o"` + kind + `}]}]}}`
	}
	attr := func(v string) string {
		return `{"baseline":{"attributes":[{"key":"k","value":` + v + `}]}}`
	}
	traffic := func(t string) string { return `{"baseline":{},"traffic":` + t + `}` }
	nest := func(n int, inner string) string {
		return `{"baseline":{"attributes":[{"key":"k","value":` + strings.Repeat(`{"arrayValue":{"values":[`, n) + inner + strings.Repeat(`]}}`, n) + `}]}}`
	}
	filler := func(n int) string {
		frame := `{"baseline":{"name":""}}`
		return `{"baseline":{"name":"` + strings.Repeat("a", n-len(frame)) + `"}}`
	}
	tests := []struct {
		name   string
		f      Format
		in     string
		accept bool
	}{
		{"kind server", FormatJSON, op(`,"kind":"SPAN_KIND_SERVER"`), true},
		{"kind consumer", FormatJSON, op(`,"kind":"SPAN_KIND_CONSUMER"`), true},
		{"kind internal", FormatJSON, op(`,"kind":"SPAN_KIND_INTERNAL"`), true},
		{"kind absent", FormatJSON, op(``), false},
		{"kind client", FormatJSON, op(`,"kind":"SPAN_KIND_CLIENT"`), false},
		{"kind producer number", FormatJSON, op(`,"kind":4`), false},
		{"kind unknown number", FormatJSON, op(`,"kind":99`), false},
		// Graph{services: [Service{id: "a", operations: [Operation{id: "", kind: 99}]}]}
		{"kind unknown number, binary", FormatBinary, "\x0a\x09\x12\x07\x0a\x01a\x1a\x02\x10\x63", false},
		{"int64 2^53 as a number", FormatJSON, attr(`{"intValue":9007199254740992}`), true},
		{"int64 above 2^53 as a number", FormatJSON, attr(`{"intValue":9007199254740993}`), false},
		{"int64 below -2^53 as a number", FormatJSON, attr(`{"intValue":-9007199254740993}`), false},
		{"int64 above 2^53 as an exponent", FormatJSON, attr(`{"intValue":1e16}`), false},
		{"int64 above 2^53 as a string", FormatJSON, attr(`{"intValue":"9007199254740993"}`), true},
		{"int64 huge exponent", FormatJSON, attr(`{"intValue":1e999999999}`), false},
		{"int64 underflow", FormatJSON, attr(`{"intValue":1e-400}`), false},
		{"int64 far underflow", FormatJSON, attr(`{"intValue":1e-9999999999}`), false},
		{"int64 fraction", FormatJSON, attr(`{"intValue":1.5}`), false},
		{"int64 whole with exponent", FormatJSON, attr(`{"intValue":150e-1}`), true},
		{"uint32 underflow", FormatJSON, traffic(`{"roots":[{"weight":1e-400}]}`), false},
		{"uint32 whole with fraction digits", FormatJSON, traffic(`{"roots":[{"weight":7.0}]}`), true},
		{"duration negative zero", FormatJSON, traffic(`{"duration":"-0s"}`), true},
		{"duration max with nanos", FormatJSON, traffic(`{"duration":"315576000000.999999999s"}`), true},
		{"yaml NEL", FormatYAML, "baseline: {name: a\u0085b}\n", false},
		{"yaml line separator", FormatYAML, "baseline: {name: \"a\u2028b\"}\n", false},
		{"yaml paragraph separator in a comment", FormatYAML, "baseline: {} # \u2029\n", false},
		{"bytes standard padded", FormatJSON, attr(`{"bytesValue":"aGk="}`), true},
		{"bytes unpadded", FormatJSON, attr(`{"bytesValue":"aGk"}`), false},
		{"bytes url-safe", FormatJSON, attr(`{"bytesValue":"-_8="}`), false},
		{"string strindex", FormatJSON, attr(`{"stringValueStrindex":3}`), false},
		{"string strindex zero but set", FormatJSON, attr(`{"stringValueStrindex":0}`), false},
		{"key strindex", FormatJSON, `{"baseline":{"attributes":[{"key":"k","keyStrindex":5,"value":{"stringValue":"x"}}]}}`, false},
		{"key strindex in a kvlist", FormatJSON, attr(`{"kvlistValue":{"values":[{"key":"n","keyStrindex":2}]}}`), false},
		{"empty key", FormatJSON, `{"baseline":{"attributes":[{"key":"","value":{"stringValue":"x"}}]}}`, false},
		{"rps zero", FormatJSON, traffic(`{"requestsPerSecond":0}`), true},
		{"rps negative", FormatJSON, traffic(`{"requestsPerSecond":-5}`), false},
		{"rps NaN", FormatJSON, traffic(`{"requestsPerSecond":"NaN"}`), false},
		{"rps infinity", FormatYAML, "baseline: {}\ntraffic: {requestsPerSecond: .inf}\n", false},
		{"duration", FormatJSON, traffic(`{"duration":"1.5s"}`), true},
		{"duration zero", FormatJSON, traffic(`{"duration":"0s"}`), true},
		{"duration max", FormatJSON, traffic(`{"duration":"315576000000s"}`), true},
		{"duration past max", FormatJSON, traffic(`{"duration":"315576000001s"}`), false},
		{"duration negative", FormatJSON, traffic(`{"duration":"-5s"}`), false},
		{"duration plus", FormatJSON, traffic(`{"duration":"+1s"}`), false},
		{"duration leading dot", FormatJSON, traffic(`{"duration":".5s"}`), false},
		{"duration trailing dot", FormatJSON, traffic(`{"duration":"1.s"}`), false},
		{"duration leading zero", FormatJSON, traffic(`{"duration":"01s"}`), false},
		{"duration ten fraction digits", FormatJSON, traffic(`{"duration":"1.0000000001s"}`), false},
		// Traffic{duration: Duration{seconds: 1, nanos: 1000000000}}
		{"duration not normalized, binary", FormatBinary, "\x0a\x00\x12\x0a\x1a\x08\x08\x01\x10\x80\x94\xeb\xdc\x03", false},
		// Traffic{duration: Duration{nanos: -1}}
		{"duration negative nanos, binary", FormatBinary, "\x0a\x00\x12\x0d\x1a\x0b\x10\xff\xff\xff\xff\xff\xff\xff\xff\xff\x01", false},
		{"depth 64", FormatJSON, nest(30, `{"stringValue":"x"}`), true},
		{"depth 65", FormatJSON, nest(30, `{"arrayValue":{}}`), false},
		{"yaml directive", FormatYAML, "%YAML 1.2\n---\nbaseline: {}\n", false},
		{"yaml directive after a comment", FormatYAML, "# c\n%TAG !e! tag:example.com,2000:\n---\nbaseline: {}\n", false},
		{"input at 1 MiB", FormatJSON, filler(MaxInputSize), true},
		{"input past 1 MiB", FormatJSON, filler(MaxInputSize + 1), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DecodeBaselineStrict([]byte(tc.in), tc.f)
			check(t, got, err, tc.accept)
			if err == nil {
				if _, err := GraphDigest(got.GetBaseline()); err != nil {
					t.Fatalf("accepted but has no digest: %v", err)
				}
			}
		})
	}
}

func TestUnknownFormat(t *testing.T) {
	if _, err := DecodeBaselineStrict([]byte("{}"), Format(0)); !errors.Is(err, ErrFormat) {
		t.Fatalf("err = %v", err)
	}
}

var hexDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

// TestGraphDigestPinned pins the canonical form and the digest of two small
// graphs to the same values the C# tests in scenario-proto carry
// (PayloadDecoderTests), so the two languages are held to one answer. A
// Duration is written with 0, 3, 6 or 9 fractional digits by protojson and
// by Google.Protobuf alike: 1.5s is "1.500s".
func TestGraphDigestPinned(t *testing.T) {
	for _, tc := range []struct{ in, canonical, digest string }{
		{`{"baseline":{"name":"g"}}`, `{"name":"g"}`, "7199022fdf9d7b64721ee7325ef2763aad707b9fceea9d58f3d076c56829c408"},
		{
			`{"baseline":{"name":"g","calls":[{"timeout":"1.5s","retries":3,"id":"c"}]}}`,
			`{"calls":[{"id":"c","retries":3,"timeout":"1.500s"}],"name":"g"}`,
			"b5a441e31ad706a8da12dd73db7af81dfdab687a3d2a96dfe57449ad103c96e5",
		},
	} {
		p, err := DecodeBaselineStrict([]byte(tc.in), FormatJSON)
		if err != nil {
			t.Fatal(err)
		}
		j, err := digestJSON.Marshal(p.GetBaseline())
		if err != nil {
			t.Fatal(err)
		}
		c, err := jcs.Transform(j)
		if err != nil {
			t.Fatal(err)
		}
		if string(c) != tc.canonical {
			t.Errorf("canonical form = %s, want %s", c, tc.canonical)
		}
		d, err := GraphDigest(p.GetBaseline())
		if err != nil {
			t.Fatal(err)
		}
		if d != tc.digest {
			t.Errorf("digest of %s = %s, want %s", tc.canonical, d, tc.digest)
		}
	}
}

func TestGraphDigest(t *testing.T) {
	a, err := DecodeBaselineStrict([]byte(`{"baseline":{"services":[{"id":"api"}],"name":"g"}}`), FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	b, err := DecodeBaselineStrict([]byte("baseline:\n  name: g\n  services:\n    - id: api\n"), FormatYAML)
	if err != nil {
		t.Fatal(err)
	}
	c, err := DecodeBaselineStrict(marshal(t, a), FormatBinary)
	if err != nil {
		t.Fatal(err)
	}
	da, err := GraphDigest(a.GetBaseline())
	if err != nil {
		t.Fatal(err)
	}
	if !hexDigest.MatchString(da) {
		t.Fatalf("digest %q is not lowercase hex SHA-256", da)
	}
	for _, p := range []*baselinev1development.BaselinePayload{b, c} {
		d, err := GraphDigest(p.GetBaseline())
		if err != nil {
			t.Fatal(err)
		}
		if d != da {
			t.Fatalf("digest differs across formats: %s vs %s", d, da)
		}
	}
	other, _ := DecodeBaselineStrict([]byte(`{"baseline":{"name":"h"}}`), FormatJSON)
	if d, _ := GraphDigest(other.GetBaseline()); d == da {
		t.Fatal("different graphs share a digest")
	}
	if _, err := GraphDigest(nil); err == nil {
		t.Fatal("nil graph got a digest")
	}
}
