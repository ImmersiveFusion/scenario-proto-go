// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

package decoder

import (
	"errors"
	"testing"

	"github.com/ImmersiveFusion/scenario-proto-go/conformance"
)

// TestConformance runs every golden vector from scenario-proto, through the
// embedded copy in package conformance (kept equal to the submodule by
// `make conformance-drift`). Each vector must give its expect.go_baseline_strict
// result, and an accepted vector must carry graph_sha256 and have that digest.
func TestConformance(t *testing.T) {
	vectors, err := conformance.Vectors()
	if errors.Is(err, conformance.ErrNoManifest) {
		t.Fatal("no embedded conformance vectors: run make sync-conformance")
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vectors {
		t.Run(v.Name, func(t *testing.T) {
			f, err := ParseFormat(v.Format)
			if err != nil {
				t.Fatal(err)
			}
			got, err := DecodeBaselineStrict(v.Bytes, f)
			switch v.Expect.GoBaselineStrict {
			case conformance.Accept:
				if err != nil {
					t.Fatalf("want accept, refused: %v", err)
				}
			case conformance.Refuse:
				if err == nil {
					t.Fatalf("want refuse (%s), accepted", deref(v.Refusal))
				}
				if !errors.Is(err, ErrRefused) {
					t.Fatalf("want a refusal, got a non-refusal error: %v", err)
				}
				t.Logf("refused as expected (%s): %v", deref(v.Refusal), err)
				return
			}
			if v.GraphSHA256 == nil {
				t.Fatal("accepted, and the manifest gives no graph_sha256: every vector the baseline reader accepts must pin its digest")
			}
			d, err := GraphDigest(got.GetBaseline())
			if err != nil {
				t.Fatalf("digest: %v", err)
			}
			if d != *v.GraphSHA256 {
				t.Fatalf("graph digest = %s, want %s", d, *v.GraphSHA256)
			}
		})
	}
}

func deref(s *string) string {
	if s == nil {
		return "no reason given"
	}
	return *s
}
