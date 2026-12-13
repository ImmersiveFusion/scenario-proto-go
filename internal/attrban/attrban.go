// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

// Package attrban refuses status and error attributes in the baseline half.
// The baseline describes a healthy system, so it never carries the keys that
// mark a failure, and never sets span status (docs/specification.md in
// scenario-proto, "The baseline attribute ban"). Lint sees only the .proto
// files; attribute keys are data, so the decoder enforces the ban.
//
// It works on any message through protoreflect. The decoder passes it the
// baseline Graph, so every opentelemetry.proto.common.v1.KeyValue reached
// from there is checked: Graph.attributes, each service's
// resource.attributes, each operation's and each call's attributes. It does
// not descend into a KeyValue's value, so a key inside a kvlist value is
// data, not an attribute key.
package attrban

import (
	"errors"
	"fmt"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

const keyValueName protoreflect.FullName = "opentelemetry.proto.common.v1.KeyValue"

// ErrBannedAttribute is returned when a baseline attribute uses a banned key.
var ErrBannedAttribute = errors.New("baseline attribute uses a status or error key")

// ErrEmptyKey is returned when a baseline attribute has an empty key.
var ErrEmptyKey = errors.New("baseline attribute has an empty key")

var bannedKeys = map[string]bool{
	"http.response.status_code": true,
	"rpc.grpc.status_code":      true,
	"error.type":                true,
	// How OpenTelemetry carries span status outside OTLP: a baseline
	// attribute with either key would set span status.
	"otel.status_code":        true,
	"otel.status_description": true,
}

const bannedPrefix = "exception."

// Banned reports whether key may not appear in the baseline half.
func Banned(key string) bool {
	return bannedKeys[key] || strings.HasPrefix(key, bannedPrefix)
}

// Check walks m and fails on the first KeyValue whose key is banned.
func Check(m protoreflect.Message) error {
	if m == nil || !m.IsValid() {
		return nil
	}
	return walk(m, string(m.Descriptor().FullName()))
}

func walk(m protoreflect.Message, path string) error {
	if m.Descriptor().FullName() == keyValueName {
		key := m.Get(m.Descriptor().Fields().ByName("key")).String()
		if key == "" {
			return fmt.Errorf("%w at %s", ErrEmptyKey, path)
		}
		if Banned(key) {
			return fmt.Errorf("%w: %q at %s", ErrBannedAttribute, key, path)
		}
		return nil
	}
	var err error
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		name := path + "." + string(fd.Name())
		switch {
		case fd.IsMap():
			if fd.MapValue().Message() == nil {
				return true
			}
			v.Map().Range(func(k protoreflect.MapKey, mv protoreflect.Value) bool {
				err = walk(mv.Message(), fmt.Sprintf("%s[%v]", name, k.Interface()))
				return err == nil
			})
		case fd.IsList():
			if fd.Message() == nil {
				return true
			}
			l := v.List()
			for i := 0; i < l.Len() && err == nil; i++ {
				err = walk(l.Get(i).Message(), fmt.Sprintf("%s[%d]", name, i))
			}
		case fd.Message() != nil:
			err = walk(v.Message(), name)
		}
		return err == nil
	})
	return err
}
