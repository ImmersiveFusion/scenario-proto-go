// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

// Package wire checks the top level of a binary BaselinePayload before it is
// unmarshalled. It needs no generated types: it walks the wire format with
// protowire.
//
// The rule (docs/specification.md in scenario-proto): a baseline reader
// accepts Payload field 3 (chaos) only when it occurs once, as wire type 2
// with length 0, spelled in exactly two bytes (0x1a 0x00). Any other form of
// field 3 is a refusal.
package wire

import (
	"bytes"
	"errors"
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
)

// ChaosField is the Payload field number of the chaos half.
const ChaosField protowire.Number = 3

// emptyChaos is the one accepted spelling of field 3: tag (3<<3 | 2) and a
// zero length, both as one-byte varints.
var emptyChaos = []byte{0x1a, 0x00}

// ErrChaos is returned for any form of field 3 other than one empty record.
var ErrChaos = errors.New("binary: chaos (field 3) is present and not a single empty record")

// ErrMalformed is returned when the input is not a well-formed sequence of
// protobuf fields.
var ErrMalformed = errors.New("binary: malformed protobuf")

// StripEmptyChaos walks the top-level fields of b. It returns b without the
// single empty field-3 record, if there is one, so that a strict unmarshal
// into BaselinePayload sees no unknown field for it. It refuses:
//   - field 3 with any wire type other than 2 (bytes);
//   - field 3 with a non-zero length;
//   - field 3 spelled with a non-minimal tag or length varint;
//   - field 3 more than once;
//   - any malformed tag or field value.
//
// Every other field is copied through unchanged; unknown fields are left for
// the caller's depth-first unknown-field check.
func StripEmptyChaos(b []byte) ([]byte, error) {
	out := make([]byte, 0, len(b))
	seen := false
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return nil, fmt.Errorf("%w: tag: %v", ErrMalformed, protowire.ParseError(n))
		}
		m := protowire.ConsumeFieldValue(num, typ, b[n:])
		if m < 0 {
			return nil, fmt.Errorf("%w: field %d: %v", ErrMalformed, num, protowire.ParseError(m))
		}
		rec := b[:n+m]
		if num == ChaosField {
			if typ != protowire.BytesType {
				return nil, fmt.Errorf("%w: wire type %d", ErrChaos, typ)
			}
			if !bytes.Equal(rec, emptyChaos) {
				return nil, fmt.Errorf("%w: record is % x", ErrChaos, rec)
			}
			if seen {
				return nil, fmt.Errorf("%w: occurs more than once", ErrChaos)
			}
			seen = true
		} else {
			out = append(out, rec...)
		}
		b = b[n+m:]
	}
	return out, nil
}
