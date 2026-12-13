// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

package semantic

import (
	"errors"
	"math"
	"testing"

	commonv1 "go.opentelemetry.io/proto/otlp/common/v1"
	tracev1 "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/known/durationpb"
)

// The package works on full names, so these tests declare stand-ins for
// the baseline messages it knows (Operation, Traffic) under the same names,
// plus a self-nesting message for the depth limit. The real generated
// types are not in this module yet.
var testFile = func() protoreflect.FileDescriptor {
	_ = tracev1.Span_SPAN_KIND_SERVER // register trace.proto
	_ = durationpb.New(0)             // register duration.proto
	opt := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
	field := func(name string, num int32, typ descriptorpb.FieldDescriptorProto_Type, typeName string) *descriptorpb.FieldDescriptorProto {
		f := &descriptorpb.FieldDescriptorProto{Name: proto.String(name), Number: proto.Int32(num), Label: opt.Enum(), Type: typ.Enum()}
		if typeName != "" {
			f.TypeName = proto.String(typeName)
		}
		return f
	}
	fdp := &descriptorpb.FileDescriptorProto{
		Name:       proto.String("semantic_test.proto"),
		Package:    proto.String("immersivefusion.proto.baseline.v1development"),
		Syntax:     proto.String("proto3"),
		Dependency: []string{"opentelemetry/proto/trace/v1/trace.proto", "google/protobuf/duration.proto", "opentelemetry/proto/common/v1/common.proto"},
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Operation"), Field: []*descriptorpb.FieldDescriptorProto{
				field("kind", 2, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".opentelemetry.proto.trace.v1.Span.SpanKind"),
			}},
			{Name: proto.String("Traffic"), Field: []*descriptorpb.FieldDescriptorProto{
				field("requests_per_second", 1, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, ""),
				field("duration", 3, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".google.protobuf.Duration"),
			}},
			{Name: proto.String("Nest"), Field: []*descriptorpb.FieldDescriptorProto{
				field("child", 1, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".immersivefusion.proto.baseline.v1development.Nest"),
				field("attribute", 2, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".opentelemetry.proto.common.v1.KeyValue"),
			}},
		},
	}
	fd, err := protodesc.NewFile(fdp, protoregistry.GlobalFiles)
	if err != nil {
		panic(err)
	}
	return fd
}()

func newMessage(name protoreflect.Name) *dynamicpb.Message {
	return dynamicpb.NewMessage(testFile.Messages().ByName(name))
}

func operation(kind protoreflect.EnumNumber) protoreflect.Message {
	m := newMessage("Operation")
	m.Set(m.Descriptor().Fields().ByName("kind"), protoreflect.ValueOfEnum(kind))
	return m
}

func traffic(rps float64, d *durationpb.Duration) protoreflect.Message {
	m := newMessage("Traffic")
	m.Set(m.Descriptor().Fields().ByName("requests_per_second"), protoreflect.ValueOfFloat64(rps))
	if d != nil {
		m.Set(m.Descriptor().Fields().ByName("duration"), protoreflect.ValueOfMessage(d.ProtoReflect()))
	}
	return m
}

// nest returns Nest messages n levels deep, the innermost holding kv.
func nest(n int, kv *commonv1.KeyValue) protoreflect.Message {
	m := newMessage("Nest")
	if kv != nil {
		m.Set(m.Descriptor().Fields().ByName("attribute"), protoreflect.ValueOfMessage(kv.ProtoReflect()))
	}
	for i := 1; i < n; i++ {
		outer := newMessage("Nest")
		outer.Set(outer.Descriptor().Fields().ByName("child"), protoreflect.ValueOfMessage(m))
		m = outer
	}
	return m
}

func TestCheck(t *testing.T) {
	str := func(s string) *commonv1.AnyValue {
		return &commonv1.AnyValue{Value: &commonv1.AnyValue_StringValue{StringValue: s}}
	}
	tests := []struct {
		name string
		m    protoreflect.Message
		want error
	}{
		{"kind server", operation(2), nil},
		{"kind consumer", operation(5), nil},
		{"kind internal", operation(1), nil},
		{"kind unspecified", operation(0), ErrValue},
		{"kind client", operation(3), ErrValue},
		{"kind producer", operation(4), ErrValue},
		{"kind undefined", operation(99), ErrValue},
		{"rps zero", traffic(0, nil), nil},
		{"rps", traffic(12.5, nil), nil},
		{"rps negative", traffic(-1, nil), ErrValue},
		{"rps NaN", traffic(math.NaN(), nil), ErrValue},
		{"rps infinity", traffic(math.Inf(1), nil), ErrValue},
		{"duration zero", traffic(1, &durationpb.Duration{}), nil},
		{"duration max", traffic(1, &durationpb.Duration{Seconds: MaxDurationSeconds, Nanos: 999_999_999}), nil},
		{"duration past max", traffic(1, &durationpb.Duration{Seconds: MaxDurationSeconds + 1}), ErrValue},
		{"duration negative seconds", traffic(1, &durationpb.Duration{Seconds: -1}), ErrValue},
		{"duration negative nanos", traffic(1, &durationpb.Duration{Nanos: -1}), ErrValue},
		{"duration nanos not normalized", traffic(1, &durationpb.Duration{Seconds: 1, Nanos: 1_000_000_000}), ErrValue},
		{"depth 64", nest(MaxDepth, nil), nil},
		{"depth 65", nest(MaxDepth+1, nil), ErrTooDeep},
		{"an array value at level 65", func() protoreflect.Message {
			kv := &commonv1.KeyValue{Key: "k", Value: &commonv1.AnyValue{Value: &commonv1.AnyValue_ArrayValue{ArrayValue: &commonv1.ArrayValue{}}}}
			return nest(MaxDepth-2, kv) // Nest 62, KeyValue 63, AnyValue 64, ArrayValue 65
		}(), ErrTooDeep},
		{"key strindex", nest(1, &commonv1.KeyValue{Key: "k", KeyStrindex: 4, Value: str("x")}), ErrValue},
		{"string strindex", nest(1, &commonv1.KeyValue{Key: "k", Value: &commonv1.AnyValue{Value: &commonv1.AnyValue_StringValueStrindex{StringValueStrindex: 3}}}), ErrValue},
		{"string strindex zero but set", nest(1, &commonv1.KeyValue{Key: "k", Value: &commonv1.AnyValue{Value: &commonv1.AnyValue_StringValueStrindex{}}}), ErrValue},
		{"strindex inside a kvlist", nest(1, &commonv1.KeyValue{Key: "k", Value: &commonv1.AnyValue{Value: &commonv1.AnyValue_KvlistValue{
			KvlistValue: &commonv1.KeyValueList{Values: []*commonv1.KeyValue{{Key: "n", KeyStrindex: 1}}},
		}}}), ErrValue},
		{"plain attribute", nest(1, &commonv1.KeyValue{Key: "k", Value: str("x")}), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := Check(tc.m)
			if tc.want == nil {
				if err != nil {
					t.Fatalf("unexpected refusal: %v", err)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}
