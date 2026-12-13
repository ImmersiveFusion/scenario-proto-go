// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

package strict

import (
	"errors"
	"testing"

	commonv1 "go.opentelemetry.io/proto/otlp/common/v1"
	resourcev1 "go.opentelemetry.io/proto/otlp/resource/v1"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// unknown is field 99, varint 1: a field no OTel message defines.
var unknown = protowire.AppendVarint(protowire.AppendTag(nil, 99, protowire.VarintType), 1)

func msg(fields ...[]byte) []byte {
	var b []byte
	for _, f := range fields {
		b = append(b, f...)
	}
	return b
}

func lenField(num protowire.Number, v []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(nil, num, protowire.BytesType), v)
}

func strField(num protowire.Number, s string) []byte {
	return protowire.AppendString(protowire.AppendTag(nil, num, protowire.BytesType), s)
}

func TestNoUnknown(t *testing.T) {
	anyStr := strField(1, "x")                           // AnyValue.string_value
	kv := msg(strField(1, "k"), lenField(2, anyStr))     // KeyValue
	kvBad := msg(kv, unknown)                            // KeyValue with an unknown field
	anyBad := msg(anyStr, unknown)                       // AnyValue with an unknown field
	kvDeep := msg(strField(1, "k"), lenField(2, anyBad)) // KeyValue -> AnyValue(unknown)
	kvlist := lenField(6, lenField(1, kvDeep))           // AnyValue.kvlist_value -> KeyValueList.values
	kvNested := msg(strField(1, "outer"), lenField(2, kvlist))

	tests := []struct {
		name string
		in   []byte
		want error
	}{
		{"clean", lenField(1, kv), nil},
		{"empty", nil, nil},
		{"top level", msg(lenField(1, kv), unknown), ErrUnknownField},
		{"in KeyValue", lenField(1, kvBad), ErrUnknownField},
		{"in AnyValue", lenField(1, kvDeep), ErrUnknownField},
		{"inside a kvlist value", lenField(1, kvNested), ErrUnknownField},
		{"second list element", msg(lenField(1, kv), lenField(1, kvBad)), ErrUnknownField},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var r resourcev1.Resource
			if err := proto.Unmarshal(tc.in, &r); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			err := NoUnknown(r.ProtoReflect())
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestNoUnknownNil(t *testing.T) {
	var r *resourcev1.Resource
	if err := NoUnknown(r.ProtoReflect()); err != nil {
		t.Fatalf("nil message: %v", err)
	}
	if err := NoUnknown((&commonv1.KeyValue{Key: "a"}).ProtoReflect()); err != nil {
		t.Fatalf("clean message: %v", err)
	}
}
