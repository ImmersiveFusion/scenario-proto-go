// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

package attrban

import (
	"errors"
	"testing"

	commonv1 "go.opentelemetry.io/proto/otlp/common/v1"
	resourcev1 "go.opentelemetry.io/proto/otlp/resource/v1"
	tracev1 "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

func kv(k string) *commonv1.KeyValue {
	return &commonv1.KeyValue{Key: k, Value: &commonv1.AnyValue{Value: &commonv1.AnyValue_StringValue{StringValue: "v"}}}
}

func TestBanned(t *testing.T) {
	for key, want := range map[string]bool{
		"http.response.status_code": true,
		"rpc.grpc.status_code":      true,
		"error.type":                true,
		"exception.type":            true,
		"exception.message":         true,
		"exception.stacktrace":      true,
		"otel.status_code":          true,
		"otel.status_description":   true,
		"otel.scope.name":           false,
		"exception":                 false,
		"exceptions.count":          false,
		"http.route":                false,
		"rpc.method":                false,
		"service.name":              false,
		"error":                     false,
		"http.response.status":      false,
		"":                          false,
	} {
		if got := Banned(key); got != want {
			t.Errorf("Banned(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestCheck(t *testing.T) {
	nested := &commonv1.KeyValue{Key: "outer", Value: &commonv1.AnyValue{Value: &commonv1.AnyValue_KvlistValue{
		KvlistValue: &commonv1.KeyValueList{Values: []*commonv1.KeyValue{kv("error.type")}},
	}}}
	tests := []struct {
		name string
		m    proto.Message
		want error
	}{
		{"clean resource", &resourcev1.Resource{Attributes: []*commonv1.KeyValue{kv("service.name")}}, nil},
		{"banned resource attribute", &resourcev1.Resource{Attributes: []*commonv1.KeyValue{kv("service.name"), kv("error.type")}}, ErrBannedAttribute},
		{"banned span attribute", &tracev1.Span{Attributes: []*commonv1.KeyValue{kv("http.response.status_code")}}, ErrBannedAttribute},
		{"banned event attribute", &tracev1.Span{Events: []*tracev1.Span_Event{{Attributes: []*commonv1.KeyValue{kv("exception.type")}}}}, ErrBannedAttribute},
		{"banned key inside a kvlist value is data", &resourcev1.Resource{Attributes: []*commonv1.KeyValue{nested}}, nil},
		{"empty", &tracev1.Span{}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := Check(tc.m.ProtoReflect()); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}
