// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

// Package jsonvalues is the schema-aware half of the JSON pre-pass
// (docs/specification.md in scenario-proto, "JSON"). It reads the JSON text
// against a message descriptor, before protojson, and refuses spellings that
// the Go and C# ProtoJSON parsers read differently:
//   - an integer field (32-bit or 64-bit) written as a JSON number that is
//     not a whole number once its exponent is applied (1e-400, 1.5): C#
//     reads such a number through a double, so 1e-400 underflows to 0;
//   - a 64-bit integer field (int64, uint64, sint64, fixed64, sfixed64)
//     written as a JSON number whose magnitude is above 2^53: C# reads such a
//     number through a double and rounds it, Go does not. Write it as a
//     string;
//   - a google.protobuf.Duration string that does not match DurationPattern
//     (no sign but "-", no leading zeros but "0", at least one digit on each
//     side of a dot);
//   - a bytes field that is not standard, padded base64 (RFC 4648 section 4).
//
// It needs no generated types: callers pass the descriptor.
package jsonvalues

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// DurationPattern is the one spelling of a Duration string.
const DurationPattern = `^-?(0|[1-9][0-9]{0,11})(\.[0-9]{1,9})?s$`

// Base64Pattern is standard, padded base64.
const Base64Pattern = `^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$`

// ErrValue is returned for a value spelled in a way the rule refuses.
var ErrValue = errors.New("json: value spelling not allowed")

var (
	durationRe = regexp.MustCompile(DurationPattern)
	base64Re   = regexp.MustCompile(Base64Pattern)
)

const durationName protoreflect.FullName = "google.protobuf.Duration"

// Check reads b, one JSON object, against md. Call it after the syntactic
// pre-pass (jsonstrict), which has refused duplicate keys and bad shapes.
// Keys the schema does not know are skipped: protojson refuses them.
func Check(b []byte, md protoreflect.MessageDescriptor) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return fmt.Errorf("%w: %v", ErrValue, err)
	}
	return message(v, md, "$")
}

func message(v any, md protoreflect.MessageDescriptor, path string) error {
	obj, ok := v.(map[string]any)
	if !ok {
		return nil // not an object where a message belongs: protojson refuses it
	}
	fields := md.Fields()
	for k, val := range obj {
		fd := fields.ByJSONName(k)
		if fd == nil {
			fd = fields.ByName(protoreflect.Name(k))
		}
		if fd == nil {
			continue
		}
		p := path + "." + k
		var err error
		switch {
		case fd.IsList():
			if arr, ok := val.([]any); ok {
				for i, e := range arr {
					if err = value(e, fd, fmt.Sprintf("%s[%d]", p, i)); err != nil {
						break
					}
				}
			}
		case fd.IsMap():
			if m, ok := val.(map[string]any); ok {
				for mk, mv := range m {
					if err = value(mv, fd.MapValue(), p+"["+mk+"]"); err != nil {
						break
					}
				}
			}
		default:
			err = value(val, fd, p)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func value(v any, fd protoreflect.FieldDescriptor, path string) error {
	switch fd.Kind() {
	case protoreflect.MessageKind, protoreflect.GroupKind:
		if fd.Message().FullName() == durationName {
			if s, ok := v.(string); ok && !durationRe.MatchString(s) {
				return fmt.Errorf("%w: duration %q at %s; want %s", ErrValue, s, path, DurationPattern)
			}
			return nil
		}
		return message(v, fd.Message(), path)
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		if n, ok := v.(json.Number); ok && !whole(string(n)) {
			return fmt.Errorf("%w: integer %s at %s is not a whole number", ErrValue, n, path)
		}
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind,
		protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		if n, ok := v.(json.Number); ok && !whole(string(n)) {
			return fmt.Errorf("%w: integer %s at %s is not a whole number", ErrValue, n, path)
		}
		if n, ok := v.(json.Number); ok && !exact(string(n)) {
			return fmt.Errorf("%w: 64-bit integer %s at %s is a JSON number above 2^53; write it as a string", ErrValue, n, path)
		}
	case protoreflect.BytesKind:
		if s, ok := v.(string); ok && !base64Re.MatchString(s) {
			return fmt.Errorf("%w: bytes at %s are not standard padded base64", ErrValue, path)
		}
	}
	return nil
}

// numberRe is the JSON number grammar, with the parts exact needs.
var numberRe = regexp.MustCompile(`^-?([0-9]+)(?:\.([0-9]+))?(?:[eE]([-+]?[0-9]+))?$`)

// maxExactDigits is 2^53 in decimal.
const maxExactDigits = "9007199254740992"

// whole reports whether a JSON number is a whole number once its exponent is
// applied, decided from its text: with leading and trailing zeros of the
// significant digits removed, the exponent left must not be negative. Zero
// is whole. An exponent too long to read is whole only when positive. The
// C# reader uses the same procedure.
func whole(n string) bool {
	m := numberRe.FindStringSubmatch(n)
	if m == nil {
		return false
	}
	frac := m[2]
	digits := strings.TrimLeft(m[1]+frac, "0")
	if digits == "" {
		return true
	}
	trimmed := strings.TrimRight(digits, "0")
	expText := strings.TrimPrefix(m[3], "+")
	negExp := strings.HasPrefix(expText, "-")
	expDigits := strings.TrimLeft(strings.TrimPrefix(expText, "-"), "0")
	if len(expDigits) > 9 {
		return !negExp
	}
	var exp int64
	if expDigits != "" {
		exp, _ = strconv.ParseInt(expDigits, 10, 64)
	}
	if negExp {
		exp = -exp
	}
	return exp-int64(len(frac))+int64(len(digits)-len(trimmed)) >= 0
}

// exact reports whether a JSON number's magnitude is at most 2^53, decided
// exactly from its text: the number of integer digits settles it, except at
// 16, where the first 16 significant digits are compared with 2^53 and any
// further non-zero digit counts. The C# reader uses the same procedure.
func exact(n string) bool {
	m := numberRe.FindStringSubmatch(n)
	if m == nil {
		return false
	}
	frac := m[2]
	digits := strings.TrimLeft(m[1]+frac, "0")
	if digits == "" {
		return true
	}
	expText := strings.TrimPrefix(m[3], "+")
	negExp := strings.HasPrefix(expText, "-")
	expDigits := strings.TrimLeft(strings.TrimPrefix(expText, "-"), "0")
	if len(expDigits) > 9 {
		return negExp
	}
	var exp int64
	if expDigits != "" {
		exp, _ = strconv.ParseInt(expDigits, 10, 64)
	}
	if negExp {
		exp = -exp
	}
	intDigits := int64(len(digits)) + exp - int64(len(frac))
	if intDigits != int64(len(maxExactDigits)) {
		return intDigits < int64(len(maxExactDigits))
	}
	head, rest := digits, ""
	if len(digits) >= len(maxExactDigits) {
		head, rest = digits[:len(maxExactDigits)], digits[len(maxExactDigits):]
	} else {
		head += strings.Repeat("0", len(maxExactDigits)-len(digits))
	}
	if c := strings.Compare(head, maxExactDigits); c != 0 {
		return c < 0
	}
	return strings.Trim(rest, "0") == ""
}
