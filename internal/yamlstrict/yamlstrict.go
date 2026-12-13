// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

// Package yamlstrict reads a baseline YAML document strictly and converts it
// to JSON, so the JSON rule (package jsonstrict, then strict protojson)
// applies to the same bytes it decoded (docs/specification.md in
// scenario-proto, "YAML"). It refuses:
//   - input that is not UTF-8, that starts with a byte order mark, or that
//     holds U+0085, U+2028 or U+2029 anywhere (YAML 1.1 reads them as line
//     breaks, YAML 1.2 does not, so readers disagree on them);
//   - anchors, aliases and merge keys (a plain << key);
//   - any explicit tag: !!str, !!int, !local, !<uri> and the non-specific
//     tag ! alike;
//   - duplicate keys in a mapping, and keys that are not scalars;
//   - more or less than one document;
//   - any directive (%YAML, %TAG or another), which can only open the
//     stream.
//
// Scalars are resolved here, not by the YAML library, so this reader and the
// C# one agree byte for byte: a quoted or block scalar is a string, and a
// plain scalar resolves by the YAML 1.2 core schema only (null, booleans,
// decimal, 0o octal and 0x hex integers, floats, .inf and .nan). Every other
// plain scalar is a string, including forms YAML 1.1 reads as other types:
// 2001-12-14, 1_000, 0b101, yes. Integers keep their exact value; a decimal
// integer with leading zeros is decimal (010 is 10).
//
// It needs no generated types.
package yamlstrict

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// MaxDepth bounds mapping and sequence nesting.
const MaxDepth = 128

var (
	// ErrAnchor is returned for an anchor, an alias or a merge key.
	ErrAnchor = errors.New("yaml: anchors, aliases and merge keys are not allowed")
	// ErrDuplicateKey is returned when a mapping repeats a key.
	ErrDuplicateKey = errors.New("yaml: duplicate key")
	// ErrTag is returned for a node with an explicit tag, or a mapping key
	// that is not a scalar.
	ErrTag = errors.New("yaml: explicit tags and non-scalar keys are not allowed")
	// ErrShape is returned for empty input, more than one document, a
	// malformed document, input that is not UTF-8, or a byte order mark.
	ErrShape = errors.New("yaml: input is not exactly one well-formed UTF-8 document")
	// ErrTooDeep is returned when nesting exceeds MaxDepth.
	ErrTooDeep = errors.New("yaml: nesting too deep")
	// ErrDirective is returned for a %YAML, %TAG or other directive.
	ErrDirective = errors.New("yaml: directives are not allowed")
)

var bom = []byte{0xEF, 0xBB, 0xBF}

// ToJSON checks b and returns the equivalent JSON, keeping mapping order.
func ToJSON(b []byte) ([]byte, error) {
	if !utf8.Valid(b) {
		return nil, fmt.Errorf("%w: not valid UTF-8", ErrShape)
	}
	if bytes.HasPrefix(b, bom) {
		return nil, fmt.Errorf("%w: starts with a byte order mark", ErrShape)
	}
	if i := bytes.IndexFunc(b, func(r rune) bool { return r == '\u0085' || r == '\u2028' || r == '\u2029' }); i >= 0 {
		return nil, fmt.Errorf("%w: U+0085, U+2028 or U+2029 at byte %d", ErrShape, i)
	}
	lines := splitLines(b)
	if directive(lines) {
		return nil, ErrDirective
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%w: empty input", ErrShape)
		}
		return nil, fmt.Errorf("%w: %v", ErrShape, err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: more than one document", ErrShape)
	}
	c := converter{lines: lines}
	var out bytes.Buffer
	if err := c.convert(&out, &doc, "$", 0); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

type converter struct {
	lines [][]byte
}

// tagged reports whether n carries an explicit tag. The YAML library marks
// most explicit tags with TaggedStyle, but files the non-specific tag "!"
// as no tag at all. Its node position, though, is the start of the node's
// properties, so a tagged node starts with '!' in the source. No untagged
// node can: a plain scalar may not start with '!', and every other node
// starts with its own indicator.
func (c *converter) tagged(n *yaml.Node) bool {
	if n.Style&yaml.TaggedStyle != 0 {
		return true
	}
	if n.Line < 1 || n.Line > len(c.lines) || n.Column < 1 {
		return false
	}
	line := c.lines[n.Line-1]
	for i := 1; i < n.Column && len(line) > 0; i++ {
		_, size := utf8.DecodeRune(line)
		line = line[size:]
	}
	return len(line) > 0 && line[0] == '!'
}

func (c *converter) convert(out *bytes.Buffer, n *yaml.Node, path string, depth int) error {
	if n.Kind == yaml.AliasNode || n.Anchor != "" {
		return fmt.Errorf("%w at %s (line %d)", ErrAnchor, path, n.Line)
	}
	if depth > MaxDepth {
		return fmt.Errorf("%w at %s", ErrTooDeep, path)
	}
	if n.Kind != yaml.DocumentNode && c.tagged(n) {
		return fmt.Errorf("%w: a tag at %s (line %d)", ErrTag, path, n.Line)
	}
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) != 1 {
			return fmt.Errorf("%w: empty document", ErrShape)
		}
		return c.convert(out, n.Content[0], path, depth)
	case yaml.MappingNode:
		out.WriteByte('{')
		seen := map[string]struct{}{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Kind == yaml.AliasNode || k.Anchor != "" {
				return fmt.Errorf("%w at %s (line %d)", ErrAnchor, path, k.Line)
			}
			if k.Kind != yaml.ScalarNode {
				return fmt.Errorf("%w: key at %s (line %d) is not a scalar", ErrTag, path, k.Line)
			}
			if c.tagged(k) {
				return fmt.Errorf("%w: a tag on a key at %s (line %d)", ErrTag, path, k.Line)
			}
			if plain(k) && k.Value == "<<" {
				return fmt.Errorf("%w: merge key at %s (line %d)", ErrAnchor, path, k.Line)
			}
			if _, dup := seen[k.Value]; dup {
				return fmt.Errorf("%w %q at %s (line %d)", ErrDuplicateKey, k.Value, path, k.Line)
			}
			seen[k.Value] = struct{}{}
			if i > 0 {
				out.WriteByte(',')
			}
			writeString(out, k.Value)
			out.WriteByte(':')
			if err := c.convert(out, v, path+"."+k.Value, depth+1); err != nil {
				return err
			}
		}
		out.WriteByte('}')
		return nil
	case yaml.SequenceNode:
		out.WriteByte('[')
		for i, e := range n.Content {
			if i > 0 {
				out.WriteByte(',')
			}
			if err := c.convert(out, e, fmt.Sprintf("%s[%d]", path, i), depth+1); err != nil {
				return err
			}
		}
		out.WriteByte(']')
		return nil
	case yaml.ScalarNode:
		if !plain(n) {
			writeString(out, n.Value)
			return nil
		}
		out.WriteString(PlainToJSON(n.Value))
		return nil
	}
	return fmt.Errorf("%w: unexpected node kind %d at %s", ErrShape, n.Kind, path)
}

// plain reports a plain (unquoted, non-block) scalar.
func plain(n *yaml.Node) bool {
	return n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) == 0
}

// The YAML 1.2 core schema, as the C# reader applies it.
var (
	decimalInt = regexp.MustCompile(`^[-+]?[0-9]+$`)
	octalInt   = regexp.MustCompile(`^0o[0-7]+$`)
	hexInt     = regexp.MustCompile(`^0x[0-9a-fA-F]+$`)
	floatRe    = regexp.MustCompile(`^([-+]?)([0-9]*)(?:\.([0-9]*))?(?:[eE]([-+]?[0-9]+))?$`)
	infinity   = regexp.MustCompile(`^([-+]?)\.(?:inf|Inf|INF)$`)
	notANumber = regexp.MustCompile(`^\.(?:nan|NaN|NAN)$`)
)

// PlainToJSON resolves a plain scalar by the YAML 1.2 core schema and
// returns its JSON text. Infinities and NaN become the ProtoJSON strings
// "Infinity", "-Infinity" and "NaN".
func PlainToJSON(v string) string {
	switch v {
	case "", "~", "null", "Null", "NULL":
		return "null"
	case "true", "True", "TRUE":
		return "true"
	case "false", "False", "FALSE":
		return "false"
	}
	var n big.Int
	switch {
	case decimalInt.MatchString(v):
		n.SetString(strings.TrimPrefix(v, "+"), 10)
		return n.String()
	case octalInt.MatchString(v):
		n.SetString(v[2:], 8)
		return n.String()
	case hexInt.MatchString(v):
		n.SetString(v[2:], 16)
		return n.String()
	}
	if m := infinity.FindStringSubmatch(v); m != nil {
		if m[1] == "-" {
			return `"-Infinity"`
		}
		return `"Infinity"`
	}
	if notANumber.MatchString(v) {
		return `"NaN"`
	}
	if f, ok := floatToJSON(v); ok {
		return f
	}
	var s bytes.Buffer
	writeString(&s, v)
	return s.String()
}

// floatToJSON rewrites a core-schema float as a JSON number with the same
// decimal value: YAML allows +1.5, .5, 1. and 007.5, JSON does not.
func floatToJSON(v string) (string, bool) {
	m := floatRe.FindStringSubmatchIndex(v)
	if m == nil {
		return "", false
	}
	group := func(i int) (string, bool) {
		if m[2*i] < 0 {
			return "", false
		}
		return v[m[2*i]:m[2*i+1]], true
	}
	sign, _ := group(1)
	intPart, _ := group(2)
	frac, hasDot := group(3)
	exp, hasExp := group(4)
	// Digits before the dot, or a dot followed by at least one digit.
	if intPart == "" && (!hasDot || frac == "") {
		return "", false
	}
	var b strings.Builder
	if sign == "-" {
		b.WriteByte('-')
	}
	if t := strings.TrimLeft(intPart, "0"); t != "" {
		b.WriteString(t)
	} else {
		b.WriteByte('0')
	}
	if frac != "" {
		b.WriteByte('.')
		b.WriteString(frac)
	}
	if hasExp {
		b.WriteByte('e')
		b.WriteString(exp)
	}
	return b.String(), true
}

// directive reports a directive: the first line that is not blank and not
// a comment starts with '%'. Directives can only open a YAML stream, and no
// node can start with '%', so that is the whole test.
func directive(lines [][]byte) bool {
	for _, l := range lines {
		t := bytes.TrimLeft(l, " \t")
		if len(t) == 0 || t[0] == '#' {
			continue
		}
		return l[0] == '%'
	}
	return false
}

// splitLines splits on the line breaks the YAML library counts: CRLF, CR,
// LF, NEL, LS and PS.
func splitLines(b []byte) [][]byte {
	var lines [][]byte
	start := 0
	for i := 0; i < len(b); {
		r, size := utf8.DecodeRune(b[i:])
		brk := 0
		switch {
		case r == '\r' && i+1 < len(b) && b[i+1] == '\n':
			brk = 2
		case r == '\r', r == '\n', r == '\u0085', r == ' ', r == ' ':
			brk = size
		}
		if brk > 0 {
			lines = append(lines, b[start:i])
			i += brk
			start = i
			continue
		}
		i += size
	}
	return append(lines, b[start:])
}

func writeString(out *bytes.Buffer, s string) {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // a string always encodes
	out.Truncate(out.Len() - 1)
}
