// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

// Package conformance ships the scenario-proto golden vectors inside this Go
// module. Go module downloads do not include submodule contents, so a
// consumer cannot read scenario-proto/conformance/ through the module; this
// package embeds a copy instead.
//
// The copy in testdata/ is made by `make sync-conformance` from the
// scenario-proto submodule, and `make conformance-drift` (run in CI) fails if
// it differs. The source of the vectors is scenario-proto; this is a mirror.
package conformance

import (
	"bytes"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

//go:embed all:testdata
var embedded embed.FS

// ManifestFile is the manifest's path inside a conformance directory.
const ManifestFile = "manifest.json"

// ErrNoManifest is returned when the directory holds no manifest, for example
// before the first `make sync-conformance`.
var ErrNoManifest = errors.New("conformance: no manifest.json")

// ErrManifest is returned for a manifest or vector that breaks the shape
// below.
var ErrManifest = errors.New("conformance: invalid manifest")

// Expected results. Each vector states one per decoder.
const (
	Accept = "accept"
	Refuse = "refuse"
)

// Vector formats.
const (
	FormatJSON   = "json"
	FormatYAML   = "yaml"
	FormatBinary = "binary"
)

// Expect is the expected result per decoder.
type Expect struct {
	// GoBaselineStrict is the result of this module's
	// decoder.DecodeBaselineStrict: "accept" or "refuse".
	GoBaselineStrict string `json:"go_baseline_strict"`
	// CSharpDecodeStrict is the result of the C# PayloadDecoder.DecodeStrict.
	CSharpDecodeStrict string `json:"csharp_decode_strict,omitempty"`
}

// Vector is one manifest entry and its input bytes.
type Vector struct {
	Name    string `json:"name"`
	File    string `json:"file"`
	Format  string `json:"format"`
	Subject string `json:"subject"`
	Expect  Expect `json:"expect"`
	// Refusal names the reason a refused vector is refused, or is nil.
	Refusal *string `json:"refusal"`
	// GraphSHA256 is the expected lowercase hex Graph digest, or nil.
	GraphSHA256 *string `json:"graph_sha256"`

	// Bytes is the decoder input: the file as is for json and yaml, and the
	// decoded hex text for binary.
	Bytes []byte `json:"-"`
}

type manifest struct {
	Vectors []Vector `json:"vectors"`
}

// Vectors returns the embedded vectors, in manifest order.
func Vectors() ([]Vector, error) {
	sub, err := fs.Sub(embedded, "testdata")
	if err != nil {
		return nil, err
	}
	return Load(sub)
}

// Load reads the manifest and every vector file from fsys, which is rooted at
// a conformance directory (the embedded copy, or scenario-proto/conformance
// through os.DirFS). Unknown manifest keys are refused, so a manifest change
// this module does not understand fails the submodule bump PR.
func Load(fsys fs.FS) ([]Vector, error) {
	raw, err := fs.ReadFile(fsys, ManifestFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoManifest
	}
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var m manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrManifest, err)
	}
	if len(m.Vectors) == 0 {
		return nil, fmt.Errorf("%w: no vectors", ErrManifest)
	}
	names := map[string]bool{}
	for i := range m.Vectors {
		v := &m.Vectors[i]
		if err := validate(v); err != nil {
			return nil, fmt.Errorf("%w: vector %d (%q): %v", ErrManifest, i, v.Name, err)
		}
		if names[v.Name] {
			return nil, fmt.Errorf("%w: duplicate vector name %q", ErrManifest, v.Name)
		}
		names[v.Name] = true
		b, err := fs.ReadFile(fsys, v.File)
		if err != nil {
			return nil, fmt.Errorf("%w: vector %q: %v", ErrManifest, v.Name, err)
		}
		if v.Format == FormatBinary {
			if b, err = decodeHex(b); err != nil {
				return nil, fmt.Errorf("%w: vector %q: %v", ErrManifest, v.Name, err)
			}
		}
		v.Bytes = b
	}
	return m.Vectors, nil
}

func validate(v *Vector) error {
	switch {
	case v.Name == "":
		return errors.New("no name")
	case !fs.ValidPath(v.File) || !strings.HasPrefix(v.File, "vectors/") || path.Clean(v.File) != v.File:
		return fmt.Errorf("file %q is not a clean path under vectors/", v.File)
	case v.Format != FormatJSON && v.Format != FormatYAML && v.Format != FormatBinary:
		return fmt.Errorf("format %q", v.Format)
	case v.Subject != "payload":
		return fmt.Errorf("subject %q", v.Subject)
	case v.Expect.GoBaselineStrict != Accept && v.Expect.GoBaselineStrict != Refuse:
		return fmt.Errorf("expect.go_baseline_strict %q", v.Expect.GoBaselineStrict)
	case v.Expect.CSharpDecodeStrict != "" && v.Expect.CSharpDecodeStrict != Accept && v.Expect.CSharpDecodeStrict != Refuse:
		return fmt.Errorf("expect.csharp_decode_strict %q", v.Expect.CSharpDecodeStrict)
	case v.GraphSHA256 != nil && !isDigest(*v.GraphSHA256):
		return fmt.Errorf("graph_sha256 %q is not 64 lowercase hex characters", *v.GraphSHA256)
	}
	return nil
}

func isDigest(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// decodeHex reads lowercase hex text; ASCII whitespace is ignored.
func decodeHex(b []byte) ([]byte, error) {
	clean := make([]byte, 0, len(b))
	for _, c := range b {
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
		case c >= '0' && c <= '9' || c >= 'a' && c <= 'f':
			clean = append(clean, c)
		default:
			return nil, fmt.Errorf("binary vector holds %q; want lowercase hex text", c)
		}
	}
	out := make([]byte, hex.DecodedLen(len(clean)))
	if _, err := hex.Decode(out, clean); err != nil {
		return nil, err
	}
	return out, nil
}
