// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ImmersiveFusion/scenario-proto-go/conformance"
)

const testManifest = `{
  "vectors": [
    {
      "name": "json-a",
      "file": "vectors/json-a.json",
      "format": "json",
      "subject": "payload",
      "expect": { "go_baseline_strict": "accept", "csharp_decode_strict": "accept" },
      "refusal": null,
      "graph_sha256": null
    },
    {
      "name": "json-b",
      "file": "vectors/json-b.json",
      "format": "json",
      "subject": "payload",
      "expect": { "go_baseline_strict": "refuse", "csharp_decode_strict": "refuse" },
      "refusal": "no baseline",
      "graph_sha256": null
    }
  ]
}
`

// The digest of {"name":"g"}, as pinned in decoder.TestGraphDigestPinned.
const digestG = "7199022fdf9d7b64721ee7325ef2763aad707b9fceea9d58f3d076c56829c408"

func fixture(t *testing.T, manifest, a, b string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "vectors"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"manifest.json": manifest, "vectors/json-a.json": a, "vectors/json-b.json": b} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "manifest.json")
}

func TestUpdateWritesOnlyTheDigests(t *testing.T) {
	path := fixture(t, testManifest, `{"baseline":{"name":"g"}}`, `{"traffic":{}}`)
	if err := run([]string{"-manifest", path, "-update"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(testManifest, `"graph_sha256": null`, `"graph_sha256": "`+digestG+`"`, 1)
	if string(got) != want {
		t.Fatalf("manifest after -update:\n%s\nwant:\n%s", got, want)
	}
	// -check now passes, and a second -update changes nothing.
	if err := run([]string{"-manifest", path, "-check"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-manifest", path, "-update"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(path)
	if !bytes.Equal(again, got) {
		t.Fatal("a second -update changed the manifest")
	}
}

func TestCheckFailsOnAStaleDigest(t *testing.T) {
	stale := strings.Replace(testManifest, `"graph_sha256": null`, `"graph_sha256": "`+strings.Repeat("0", 64)+`"`, 1)
	path := fixture(t, stale, `{"baseline":{"name":"g"}}`, `{"traffic":{}}`)
	var out bytes.Buffer
	if err := run([]string{"-manifest", path, "-check"}, &out); err == nil {
		t.Fatal("a stale digest passed -check")
	}
	if !strings.Contains(out.String(), "json-a") {
		t.Fatalf("report does not name the vector: %s", out.String())
	}
}

func TestDisagreementWritesNothing(t *testing.T) {
	// json-b is expected to be refused but carries a valid baseline.
	path := fixture(t, testManifest, `{"baseline":{"name":"g"}}`, `{"baseline":{"name":"h"}}`)
	if err := run([]string{"-manifest", path, "-update"}, &bytes.Buffer{}); err == nil {
		t.Fatal("a vector that disagrees with its expectation was accepted")
	}
	got, _ := os.ReadFile(path)
	if string(got) != testManifest {
		t.Fatal("the manifest was written despite a disagreement")
	}
}

func TestFlags(t *testing.T) {
	for _, args := range [][]string{
		{"-update"},
		{"-update", "-check", "-manifest", "manifest.json"},
		{"-manifest", "other.json"},
		{"extra"},
	} {
		if err := run(args, &bytes.Buffer{}); err == nil {
			t.Errorf("%q: want an error", args)
		}
	}
}

// TestEmbedded checks the embedded copy: every vector gives its expected
// result, and every committed graph_sha256 is what the decoder computes.
func TestEmbedded(t *testing.T) {
	if _, err := conformance.Vectors(); err == conformance.ErrNoManifest {
		t.Skip("no embedded vectors yet: run make sync-conformance")
	}
	var out bytes.Buffer
	if err := run([]string{"-check"}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
}
