// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

package conformance

import (
	"bytes"
	"errors"
	"testing"
	"testing/fstest"
)

const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func fsWith(manifest string, files map[string]string) fstest.MapFS {
	m := fstest.MapFS{ManifestFile: {Data: []byte(manifest)}}
	for k, v := range files {
		m[k] = &fstest.MapFile{Data: []byte(v)}
	}
	return m
}

func TestLoad(t *testing.T) {
	fsys := fsWith(`{"vectors":[
	  {"name":"baseline-json","file":"vectors/a.json","format":"json","subject":"payload",
	   "expect":{"go_baseline_strict":"accept","csharp_decode_strict":"accept"},"refusal":null,"graph_sha256":"`+digest+`"},
	  {"name":"chaos-binary","file":"vectors/b.hex","format":"binary","subject":"payload",
	   "expect":{"go_baseline_strict":"refuse","csharp_decode_strict":"accept"},"refusal":"chaos-present","graph_sha256":null}
	]}`, map[string]string{
		"vectors/a.json": "{\"baseline\":{}}\r\n",
		"vectors/b.hex":  "1a02\n0a00\n",
	})
	vs, err := Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 2 {
		t.Fatalf("got %d vectors", len(vs))
	}
	if string(vs[0].Bytes) != "{\"baseline\":{}}\r\n" {
		t.Errorf("json bytes changed: %q", vs[0].Bytes)
	}
	if vs[0].GraphSHA256 == nil || *vs[0].GraphSHA256 != digest {
		t.Errorf("graph_sha256 = %v", vs[0].GraphSHA256)
	}
	if !bytes.Equal(vs[1].Bytes, []byte{0x1a, 0x02, 0x0a, 0x00}) {
		t.Errorf("binary bytes = % x", vs[1].Bytes)
	}
	if vs[1].Refusal == nil || *vs[1].Refusal != "chaos-present" || vs[1].Expect.GoBaselineStrict != Refuse {
		t.Errorf("refusal fields = %+v", vs[1])
	}
}

func TestLoadRefuses(t *testing.T) {
	ok := `"expect":{"go_baseline_strict":"accept"},"refusal":null,"graph_sha256":null`
	files := map[string]string{"vectors/a.json": "{}", "vectors/a.hex": "1A00"}
	tests := map[string]string{
		"unknown top-level key": `{"vectors":[],"extra":1}`,
		"no vectors":            `{"vectors":[]}`,
		"unknown vector key":    `{"vectors":[{"name":"a","file":"vectors/a.json","format":"json","subject":"payload",` + ok + `,"x":1}]}`,
		"bad format":            `{"vectors":[{"name":"a","file":"vectors/a.json","format":"toml","subject":"payload",` + ok + `}]}`,
		"bad subject":           `{"vectors":[{"name":"a","file":"vectors/a.json","format":"json","subject":"graph",` + ok + `}]}`,
		"bad expect":            `{"vectors":[{"name":"a","file":"vectors/a.json","format":"json","subject":"payload","expect":{"go_baseline_strict":"maybe"}}]}`,
		"path escape":           `{"vectors":[{"name":"a","file":"../a.json","format":"json","subject":"payload",` + ok + `}]}`,
		"outside vectors":       `{"vectors":[{"name":"a","file":"manifest.json","format":"json","subject":"payload",` + ok + `}]}`,
		"missing file":          `{"vectors":[{"name":"a","file":"vectors/none.json","format":"json","subject":"payload",` + ok + `}]}`,
		"uppercase hex":         `{"vectors":[{"name":"a","file":"vectors/a.hex","format":"binary","subject":"payload",` + ok + `}]}`,
		"duplicate name":        `{"vectors":[{"name":"a","file":"vectors/a.json","format":"json","subject":"payload",` + ok + `},{"name":"a","file":"vectors/a.json","format":"json","subject":"payload",` + ok + `}]}`,
		"bad digest":            `{"vectors":[{"name":"a","file":"vectors/a.json","format":"json","subject":"payload","expect":{"go_baseline_strict":"accept"},"graph_sha256":"ABC"}]}`,
	}
	for name, m := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(fsWith(m, files)); !errors.Is(err, ErrManifest) {
				t.Fatalf("err = %v, want %v", err, ErrManifest)
			}
		})
	}
	if _, err := Load(fstest.MapFS{}); !errors.Is(err, ErrNoManifest) {
		t.Fatalf("empty fs: err = %v", err)
	}
}

// TestEmbedded checks the embedded copy. Before the first sync it holds only
// .keep, so Vectors reports ErrNoManifest; after it, every vector must load.
func TestEmbedded(t *testing.T) {
	vs, err := Vectors()
	if errors.Is(err, ErrNoManifest) {
		t.Skip("no embedded vectors yet: run make sync-conformance once scenario-proto has conformance/")
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d embedded vectors", len(vs))
}
