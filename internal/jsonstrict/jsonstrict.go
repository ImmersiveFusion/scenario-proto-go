// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

// Package jsonstrict is the pre-pass that runs before strict protojson on a
// baseline JSON document (docs/specification.md in scenario-proto):
//   - the input is valid UTF-8 (encoding/json would replace a bad byte with
//     U+FFFD and read on);
//   - the input is exactly one JSON value, a top-level object;
//   - no object, at any depth, repeats a key (protojson would let the last
//     one win, so two readers could disagree);
//   - "chaos" is accepted only when absent or exactly {} (whitespace inside
//     the braces is allowed); null, {"faults": []} and every other form are
//     refused, so the baseline run has one spelling. An accepted {} is
//     removed, so protojson into BaselinePayload never sees it.
//
// It needs no generated types.
package jsonstrict

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

// MaxDepth bounds object and array nesting in the pre-pass.
const MaxDepth = 128

// ChaosKey is the JSON name of Payload field 3. Its proto name is the same.
const ChaosKey = "chaos"

var (
	// ErrDuplicateKey is returned when an object repeats a key.
	ErrDuplicateKey = errors.New("json: duplicate key")
	// ErrChaos is returned when chaos is present and not exactly {}.
	ErrChaos = errors.New("json: chaos is present and not exactly {}")
	// ErrShape is returned for input that is not one top-level JSON object,
	// or is not valid UTF-8.
	ErrShape = errors.New("json: input is not a single top-level object")
	// ErrTooDeep is returned when nesting exceeds MaxDepth.
	ErrTooDeep = errors.New("json: nesting too deep")
)

// Prepare runs CheckDuplicateKeys, then StripEmptyChaos, and returns the bytes
// protojson should decode.
func Prepare(b []byte) ([]byte, error) {
	if !utf8.Valid(b) {
		return nil, fmt.Errorf("%w: not valid UTF-8", ErrShape)
	}
	if err := CheckDuplicateKeys(b); err != nil {
		return nil, err
	}
	return StripEmptyChaos(b)
}

// CheckDuplicateKeys reads b as one JSON value with encoding/json tokens and
// fails if any object repeats a key (compared after unescaping, so "a" and
// "\u0061" are the same key), if the input holds more or less than one value,
// or if it nests deeper than MaxDepth.
func CheckDuplicateKeys(b []byte) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := value(dec, "$", 0); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%w: empty input", ErrShape)
		}
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("%w: data after the top-level value", ErrShape)
	}
	return nil
}

func value(dec *json.Decoder, path string, depth int) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	if depth >= MaxDepth {
		return fmt.Errorf("%w at %s", ErrTooDeep, path)
	}
	switch d {
	case '{':
		seen := map[string]struct{}{}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return err
			}
			k, ok := kt.(string)
			if !ok {
				return fmt.Errorf("%w: object key at %s is not a string", ErrShape, path)
			}
			if _, dup := seen[k]; dup {
				return fmt.Errorf("%w %q at %s", ErrDuplicateKey, k, path)
			}
			seen[k] = struct{}{}
			if err := value(dec, path+"."+k, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for i := 0; dec.More(); i++ {
			if err := value(dec, fmt.Sprintf("%s[%d]", path, i), depth+1); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("%w: unexpected %q at %s", ErrShape, d, path)
	}
	_, err = dec.Token() // the closing delimiter
	return err
}

// StripEmptyChaos requires b to be a top-level JSON object. If it has no
// "chaos" member, b is returned unchanged. If "chaos" is exactly an empty
// object, the member is removed and the object is re-encoded (keys sorted,
// whitespace removed, member values byte for byte). Any other chaos value is
// refused. Call it only after CheckDuplicateKeys.
func StripEmptyChaos(b []byte) ([]byte, error) {
	trimmed := bytes.TrimLeft(b, " \t\r\n")
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, ErrShape
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(b, &obj); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrShape, err)
	}
	raw, ok := obj[ChaosKey]
	if !ok {
		return b, nil
	}
	if !emptyObject(raw) {
		return nil, fmt.Errorf("%w: got %s", ErrChaos, raw)
	}
	delete(obj, ChaosKey)
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(obj); err != nil {
		return nil, err
	}
	return bytes.TrimRight(out.Bytes(), "\n"), nil
}

func emptyObject(raw json.RawMessage) bool {
	dec := json.NewDecoder(bytes.NewReader(raw))
	open, err := dec.Token()
	if err != nil || open != json.Delim('{') {
		return false
	}
	closing, err := dec.Token()
	if err != nil || closing != json.Delim('}') {
		return false
	}
	_, err = dec.Token()
	return err == io.EOF
}
