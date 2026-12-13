// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

// Package strict refuses a decoded message that carries unknown fields at any
// depth. It works on any message through protoreflect, so it needs no
// generated scenario types.
package strict

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// ErrUnknownField is returned when a message, or any message inside it, holds
// fields its schema does not define.
var ErrUnknownField = errors.New("unknown field")

// NoUnknown walks m depth first and fails on the first message whose
// GetUnknown() is non-empty. The error names the path to that message.
func NoUnknown(m protoreflect.Message) error {
	if m == nil || !m.IsValid() {
		return nil
	}
	return walk(m, string(m.Descriptor().FullName()))
}

func walk(m protoreflect.Message, path string) error {
	if u := m.GetUnknown(); len(u) > 0 {
		return fmt.Errorf("%w at %s (%d bytes)", ErrUnknownField, path, len(u))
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
