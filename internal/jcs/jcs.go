// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

// Package jcs is a small RFC 8785 JSON Canonicalization Scheme (JCS)
// implementation, used for the Graph digest:
//   - object members sorted by their keys as UTF-16 code units;
//   - no whitespace;
//   - strings with the minimal JSON escapes (\b \t \n \f \r \" \\, other
//     control characters as \u00xx in lowercase hex, everything else literal);
//   - numbers in the ECMAScript Number-to-String form.
//
// Input with a duplicate key, more than one value, or a number that is not a
// finite IEEE 754 double is refused.
package jcs

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// MaxDepth bounds object and array nesting.
const MaxDepth = 128

// ErrInvalid is returned for input JCS cannot canonicalize.
var ErrInvalid = errors.New("jcs: invalid input")

// Transform returns the canonical form of the JSON value in b.
func Transform(b []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var out bytes.Buffer
	if err := value(dec, &out, 0); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%w: empty input", ErrInvalid)
		}
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("%w: data after the value", ErrInvalid)
	}
	return out.Bytes(), nil
}

// SHA256Hex canonicalizes b and returns the lowercase hex SHA-256 of the
// canonical bytes.
func SHA256Hex(b []byte) (string, error) {
	c, err := Transform(b)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(c)
	return hex.EncodeToString(sum[:]), nil
}

type member struct {
	key   string
	units []uint16
	value []byte
}

func value(dec *json.Decoder, out *bytes.Buffer, depth int) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch t := tok.(type) {
	case nil:
		out.WriteString("null")
	case bool:
		out.WriteString(strconv.FormatBool(t))
	case string:
		writeString(out, t)
	case json.Number:
		f, err := strconv.ParseFloat(string(t), 64)
		if err != nil {
			return fmt.Errorf("%w: number %s: %v", ErrInvalid, t, err)
		}
		s, err := FormatNumber(f)
		if err != nil {
			return err
		}
		out.WriteString(s)
	case json.Delim:
		if depth >= MaxDepth {
			return fmt.Errorf("%w: nesting too deep", ErrInvalid)
		}
		switch t {
		case '{':
			var members []member
			seen := map[string]struct{}{}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return err
				}
				k := kt.(string) // the decoder only yields string keys
				if _, dup := seen[k]; dup {
					return fmt.Errorf("%w: duplicate key %q", ErrInvalid, k)
				}
				seen[k] = struct{}{}
				var v bytes.Buffer
				if err := value(dec, &v, depth+1); err != nil {
					return err
				}
				members = append(members, member{key: k, units: utf16.Encode([]rune(k)), value: v.Bytes()})
			}
			slices.SortFunc(members, func(a, b member) int { return slices.Compare(a.units, b.units) })
			out.WriteByte('{')
			for i, m := range members {
				if i > 0 {
					out.WriteByte(',')
				}
				writeString(out, m.key)
				out.WriteByte(':')
				out.Write(m.value)
			}
			out.WriteByte('}')
		case '[':
			out.WriteByte('[')
			for i := 0; dec.More(); i++ {
				if i > 0 {
					out.WriteByte(',')
				}
				if err := value(dec, out, depth+1); err != nil {
					return err
				}
			}
			out.WriteByte(']')
		default:
			return fmt.Errorf("%w: unexpected %q", ErrInvalid, t)
		}
		if _, err := dec.Token(); err != nil { // the closing delimiter
			return err
		}
	}
	return nil
}

const hexDigits = "0123456789abcdef"

func writeString(out *bytes.Buffer, s string) {
	out.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			out.WriteString(`\"`)
		case '\\':
			out.WriteString(`\\`)
		case '\b':
			out.WriteString(`\b`)
		case '\f':
			out.WriteString(`\f`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case '\t':
			out.WriteString(`\t`)
		default:
			if r < 0x20 {
				out.WriteString(`\u00`)
				out.WriteByte(hexDigits[r>>4])
				out.WriteByte(hexDigits[r&0xf])
			} else {
				out.WriteRune(r)
			}
		}
	}
	out.WriteByte('"')
}

// FormatNumber serializes f as ECMAScript's Number.prototype.toString does
// (RFC 8785 section 3.2.2.3). Go's shortest round-trip digits are the same
// digits ECMAScript selects; only the layout differs.
func FormatNumber(f float64) (string, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "", fmt.Errorf("%w: %v is not a finite number", ErrInvalid, f)
	}
	if f == 0 {
		return "0", nil // also -0
	}
	sign := ""
	if f < 0 {
		sign = "-"
		f = -f
	}
	e := strconv.FormatFloat(f, 'e', -1, 64) // d.ddddde±XX
	mant, exp, _ := strings.Cut(e, "e")
	digits := strings.Replace(mant, ".", "", 1)
	x, err := strconv.Atoi(exp)
	if err != nil {
		return "", err
	}
	k := len(digits)
	n := x + 1
	var s string
	switch {
	case k <= n && n <= 21:
		s = digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		s = digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		s = "0." + strings.Repeat("0", -n) + digits
	default:
		es := "+"
		if n-1 < 0 {
			es = "-"
		}
		m := digits[:1]
		if k > 1 {
			m += "." + digits[1:]
		}
		s = m + "e" + es + strconv.Itoa(abs(n-1))
	}
	return sign + s, nil
}

func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}
