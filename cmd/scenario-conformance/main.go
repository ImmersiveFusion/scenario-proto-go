// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

// Command scenario-conformance runs the conformance vectors through the
// baseline reference decoder and computes the graph digest of every vector
// it accepts.
//
// It reads a conformance directory (scenario-proto's conformance/, or this
// module's embedded copy when -manifest is not given). Every vector must
// give its expect.go_baseline_strict result; if one does not, the command
// fails and writes nothing. graph_sha256 is the digest for a vector the
// baseline reader accepts, and null for every other vector: a digest is
// computed only after a strict decode that accepted the input.
//
// Usage:
//
//	scenario-conformance [-manifest conformance/manifest.json] [-update | -check]
//
// With no flag it prints one line per vector: the name and graph_sha256.
// -update rewrites graph_sha256 in the manifest in place, leaving every
// other byte as it was. -check fails if a committed graph_sha256 differs.
// scenario-proto's `make conformance-update` runs it with -update.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"github.com/ImmersiveFusion/scenario-proto-go/conformance"
	"github.com/ImmersiveFusion/scenario-proto-go/decoder"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "scenario-conformance:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("scenario-conformance", flag.ContinueOnError)
	manifest := fs.String("manifest", "", "path to a conformance manifest.json; empty reads the embedded copy")
	update := fs.Bool("update", false, "rewrite graph_sha256 in the manifest")
	check := fs.Bool("check", false, "fail if a committed graph_sha256 differs")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments %q", fs.Args())
	}
	if *update && *check {
		return errors.New("-update and -check are exclusive")
	}
	if *update && *manifest == "" {
		return errors.New("-update needs -manifest")
	}

	var vectors []conformance.Vector
	var err error
	if *manifest == "" {
		vectors, err = conformance.Vectors()
	} else {
		if filepath.Base(*manifest) != conformance.ManifestFile {
			return fmt.Errorf("-manifest must name a %s", conformance.ManifestFile)
		}
		vectors, err = conformance.Load(os.DirFS(filepath.Dir(*manifest)))
	}
	if err != nil {
		return err
	}

	digests, err := Digests(vectors)
	if err != nil {
		return err
	}

	switch {
	case *update:
		raw, err := os.ReadFile(*manifest)
		if err != nil {
			return err
		}
		out, err := Rewrite(raw, vectors, digests)
		if err != nil {
			return err
		}
		if bytes.Equal(out, raw) {
			return nil
		}
		return os.WriteFile(*manifest, out, 0o644)
	case *check:
		var bad int
		for _, v := range vectors {
			if got, want := digests[v.Name], v.GraphSHA256; !sameDigest(got, want) {
				fmt.Fprintf(stdout, "%s: graph_sha256 is %s, the decoder gives %s\n", v.Name, show(want), show(got))
				bad++
			}
		}
		if bad > 0 {
			return fmt.Errorf("%d graph_sha256 value(s) differ: run make conformance-update in scenario-proto", bad)
		}
		return nil
	}
	for _, v := range vectors {
		fmt.Fprintf(stdout, "%s\t%s\n", v.Name, show(digests[v.Name]))
	}
	return nil
}

// Digests decodes every vector with decoder.DecodeBaselineStrict and returns
// the graph digest by vector name, nil for a vector it refuses. It fails if
// any vector's result differs from expect.go_baseline_strict.
func Digests(vectors []conformance.Vector) (map[string]*string, error) {
	out := make(map[string]*string, len(vectors))
	var mismatches []error
	for _, v := range vectors {
		f, err := decoder.ParseFormat(v.Format)
		if err != nil {
			return nil, err
		}
		p, err := decoder.DecodeBaselineStrict(v.Bytes, f)
		switch {
		case err != nil && !errors.Is(err, decoder.ErrRefused):
			return nil, fmt.Errorf("%s: %w", v.Name, err)
		case err != nil && v.Expect.GoBaselineStrict == conformance.Accept:
			mismatches = append(mismatches, fmt.Errorf("%s: want accept, refused: %w", v.Name, err))
		case err == nil && v.Expect.GoBaselineStrict == conformance.Refuse:
			mismatches = append(mismatches, fmt.Errorf("%s: want refuse, accepted", v.Name))
		case err == nil:
			d, err := decoder.GraphDigest(p.GetBaseline())
			if err != nil {
				return nil, fmt.Errorf("%s: %w", v.Name, err)
			}
			out[v.Name] = &d
		default:
			out[v.Name] = nil
		}
	}
	if len(mismatches) > 0 {
		return nil, errors.Join(append([]error{errors.New("vectors disagree with expect.go_baseline_strict; nothing written")}, mismatches...)...)
	}
	return out, nil
}

var digestValue = regexp.MustCompile(`"graph_sha256"\s*:\s*(null|"[^"]*")`)

// Rewrite returns raw with each vector's graph_sha256 value replaced by its
// digest, leaving every other byte as it was. It finds each vector by its
// "name" member and rewrites the first graph_sha256 after it, before the
// next vector's name. The result is read back and checked.
func Rewrite(raw []byte, vectors []conformance.Vector, digests map[string]*string) ([]byte, error) {
	out := append([]byte(nil), raw...)
	for i, v := range vectors {
		name, err := json.Marshal(v.Name)
		if err != nil {
			return nil, err
		}
		at := nameIndex(out, name, i)
		if at < 0 {
			return nil, fmt.Errorf("%s: name not found in the manifest", v.Name)
		}
		end := len(out)
		if next := nextName(out, at+1); next >= 0 {
			end = next
		}
		loc := digestValue.FindSubmatchIndex(out[at:end])
		if loc == nil {
			return nil, fmt.Errorf("%s: no graph_sha256 member", v.Name)
		}
		value := []byte("null")
		if d := digests[v.Name]; d != nil {
			value = []byte(`"` + *d + `"`)
		}
		start, stop := at+loc[2], at+loc[3]
		out = append(out[:start:start], append(value, out[stop:]...)...)
	}

	// Read the result back: the same manifest, with the new digests.
	var back struct {
		Vectors []struct {
			Name        string  `json:"name"`
			GraphSHA256 *string `json:"graph_sha256"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(out, &back); err != nil {
		return nil, fmt.Errorf("rewritten manifest does not parse: %w", err)
	}
	if len(back.Vectors) != len(vectors) {
		return nil, errors.New("rewritten manifest lost a vector")
	}
	for i, b := range back.Vectors {
		if b.Name != vectors[i].Name || !sameDigest(b.GraphSHA256, digests[b.Name]) {
			return nil, fmt.Errorf("rewritten manifest is wrong at %s", b.Name)
		}
	}
	return out, nil
}

var nameMember = regexp.MustCompile(`"name"\s*:\s*`)

// nameIndex returns the offset of the n-th (0-based) "name" member, after
// checking that its value is name.
func nameIndex(b, name []byte, n int) int {
	locs := nameMember.FindAllIndex(b, -1)
	if n >= len(locs) {
		return -1
	}
	if !bytes.HasPrefix(b[locs[n][1]:], name) {
		return -1
	}
	return locs[n][0]
}

func nextName(b []byte, from int) int {
	loc := nameMember.FindIndex(b[from:])
	if loc == nil {
		return -1
	}
	return from + loc[0]
}

func sameDigest(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func show(d *string) string {
	if d == nil {
		return "null"
	}
	return *d
}
