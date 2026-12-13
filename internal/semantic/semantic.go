// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

// Package semantic checks the values of a decoded baseline payload, the
// rules the wire format cannot express (docs/specification.md in
// scenario-proto, "Values" and "Limits"):
//   - message nesting is at most MaxDepth levels, the payload being level 1;
//   - every enum value is one the schema defines, and Operation.kind is
//     SPAN_KIND_INTERNAL, SPAN_KIND_SERVER or SPAN_KIND_CONSUMER;
//   - Traffic.requests_per_second is finite and not negative;
//   - every google.protobuf.Duration has seconds in 0..315576000000 and
//     nanos in 0..999999999: not negative, in range and normalized;
//   - no KeyValue sets key_strindex and no AnyValue sets
//     string_value_strindex, at any depth (profiling dictionary references
//     mean nothing in a scenario).
//
// It works on any message through protoreflect, so it needs no generated
// scenario types.
package semantic

import (
	"errors"
	"fmt"
	"math"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// MaxDepth is the deepest message nesting a strict reader accepts. The
// payload is level 1.
const MaxDepth = 64

// MaxDurationSeconds is the largest google.protobuf.Duration seconds value.
const MaxDurationSeconds = 315576000000

var (
	// ErrTooDeep is returned when messages nest deeper than MaxDepth.
	ErrTooDeep = errors.New("message nesting is deeper than 64 levels")
	// ErrValue is returned for a value the rule does not allow.
	ErrValue = errors.New("value not allowed")
)

const (
	durationName     protoreflect.FullName = "google.protobuf.Duration"
	operationName    protoreflect.FullName = "immersivefusion.proto.baseline.v1development.Operation"
	rpsName          protoreflect.FullName = "immersivefusion.proto.baseline.v1development.Traffic.requests_per_second"
	keyStrindex      protoreflect.FullName = "opentelemetry.proto.common.v1.KeyValue.key_strindex"
	stringValueIndex protoreflect.FullName = "opentelemetry.proto.common.v1.AnyValue.string_value_strindex"
)

// The Operation.kind values a baseline may use: SPAN_KIND_INTERNAL (1),
// SPAN_KIND_SERVER (2) and SPAN_KIND_CONSUMER (5). A call makes the client
// and producer spans.
var operationKinds = map[protoreflect.EnumNumber]bool{1: true, 2: true, 5: true}

// Check walks m and fails on the first value the rule refuses.
func Check(m protoreflect.Message) error {
	if m == nil || !m.IsValid() {
		return nil
	}
	return walk(m, string(m.Descriptor().FullName()), 1)
}

func walk(m protoreflect.Message, path string, depth int) error {
	if depth > MaxDepth {
		return fmt.Errorf("%w at %s", ErrTooDeep, path)
	}
	md := m.Descriptor()
	switch md.FullName() {
	case durationName:
		secs := m.Get(md.Fields().ByName("seconds")).Int()
		nanos := m.Get(md.Fields().ByName("nanos")).Int()
		if secs < 0 || secs > MaxDurationSeconds || nanos < 0 || nanos > 999_999_999 {
			return fmt.Errorf("%w: duration %ds %dns at %s is negative, out of range or not normalized", ErrValue, secs, nanos, path)
		}
		return nil
	case operationName:
		fd := md.Fields().ByName("kind")
		if k := m.Get(fd).Enum(); !operationKinds[k] {
			return fmt.Errorf("%w: Operation.kind %d at %s; want SPAN_KIND_SERVER, SPAN_KIND_CONSUMER or SPAN_KIND_INTERNAL", ErrValue, k, path)
		}
	}
	var err error
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		name := path + "." + string(fd.Name())
		switch {
		case fd.IsMap():
			v.Map().Range(func(k protoreflect.MapKey, mv protoreflect.Value) bool {
				err = value(fd.MapValue(), mv, fmt.Sprintf("%s[%v]", name, k.Interface()), depth)
				return err == nil
			})
		case fd.IsList():
			l := v.List()
			for i := 0; i < l.Len() && err == nil; i++ {
				err = value(fd, l.Get(i), fmt.Sprintf("%s[%d]", name, i), depth)
			}
		default:
			err = value(fd, v, name, depth)
		}
		return err == nil
	})
	return err
}

func value(fd protoreflect.FieldDescriptor, v protoreflect.Value, path string, depth int) error {
	switch fd.FullName() {
	case keyStrindex, stringValueIndex:
		// Range visits only a set field: key_strindex when it is not zero,
		// the oneof member whenever it is set.
		return fmt.Errorf("%w: %s is set at %s", ErrValue, fd.Name(), path)
	case rpsName:
		if f := v.Float(); math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
			return fmt.Errorf("%w: requests_per_second %v at %s; want a finite number, not negative", ErrValue, f, path)
		}
	}
	switch fd.Kind() {
	case protoreflect.EnumKind:
		if fd.Enum().Values().ByNumber(v.Enum()) == nil {
			return fmt.Errorf("%w: %d is not a %s value at %s", ErrValue, v.Enum(), fd.Enum().FullName(), path)
		}
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return walk(v.Message(), path, depth+1)
	}
	return nil
}
