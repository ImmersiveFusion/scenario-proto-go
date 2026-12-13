// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"bytes"
	"errors"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

// graph is a stand-in field 1 record: a length-delimited message holding a
// name ("g").
func graph() []byte {
	var inner []byte
	inner = protowire.AppendTag(inner, 1, protowire.BytesType)
	inner = protowire.AppendString(inner, "g")
	var b []byte
	b = protowire.AppendTag(b, 1, protowire.BytesType)
	return protowire.AppendBytes(b, inner)
}

func cat(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

func TestStripEmptyChaos(t *testing.T) {
	g := graph()
	tests := []struct {
		name    string
		in      []byte
		want    []byte
		wantErr error
	}{
		{name: "no chaos", in: g, want: g},
		{name: "empty input", in: nil, want: []byte{}},
		{name: "one empty chaos is stripped", in: cat(g, []byte{0x1a, 0x00}), want: g},
		{name: "empty chaos first", in: cat([]byte{0x1a, 0x00}, g), want: g},
		{name: "empty chaos twice", in: cat(g, []byte{0x1a, 0x00, 0x1a, 0x00}), wantErr: ErrChaos},
		{name: "non-empty chaos", in: cat(g, []byte{0x1a, 0x02, 0x0a, 0x00}), wantErr: ErrChaos},
		{name: "chaos as varint", in: cat(g, []byte{0x18, 0x00}), wantErr: ErrChaos},
		{name: "chaos as fixed32", in: cat(g, []byte{0x1d, 0, 0, 0, 0}), wantErr: ErrChaos},
		{name: "chaos as fixed64", in: cat(g, []byte{0x19, 0, 0, 0, 0, 0, 0, 0, 0}), wantErr: ErrChaos},
		{name: "chaos as group", in: cat(g, []byte{0x1b, 0x1c}), wantErr: ErrChaos},
		{name: "chaos with non-minimal length", in: cat(g, []byte{0x1a, 0x80, 0x00}), wantErr: ErrChaos},
		{name: "chaos with non-minimal tag", in: cat(g, []byte{0x9a, 0x00, 0x00}), wantErr: ErrChaos},
		{name: "truncated length", in: cat(g, []byte{0x1a}), wantErr: ErrMalformed},
		{name: "length past end", in: cat(g, []byte{0x1a, 0x05, 0x00}), wantErr: ErrMalformed},
		{name: "field number zero", in: []byte{0x02, 0x00}, wantErr: ErrMalformed},
		{name: "unknown field passes through", in: cat(g, []byte{0xa0, 0x06, 0x01}), want: cat(g, []byte{0xa0, 0x06, 0x01})},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := StripEmptyChaos(tc.in)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				if got != nil {
					t.Fatalf("refused input returned bytes % x", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !bytes.Equal(got, tc.want) {
				t.Fatalf("got % x, want % x", got, tc.want)
			}
		})
	}
}
