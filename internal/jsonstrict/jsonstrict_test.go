// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

package jsonstrict

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckDuplicateKeys(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want error
	}{
		{"flat", `{"a":1,"b":2}`, nil},
		{"same key in sibling objects", `{"a":{"x":1},"b":{"x":2}}`, nil},
		{"same key at two depths", `{"x":{"x":1}}`, nil},
		{"top-level duplicate", `{"a":1,"a":2}`, ErrDuplicateKey},
		{"nested duplicate", `{"a":{"b":1,"b":1}}`, ErrDuplicateKey},
		{"duplicate inside array element", `{"a":[{"k":1},{"k":1,"k":2}]}`, ErrDuplicateKey},
		{"escaped duplicate", `{"a":1,"\u0061":2}`, ErrDuplicateKey},
		{"empty input", ``, ErrShape},
		{"whitespace only", " \n", ErrShape},
		{"two values", `{} {}`, ErrShape},
		{"trailing garbage", `{}x`, ErrShape},
		{"too deep", strings.Repeat("[", MaxDepth+1) + strings.Repeat("]", MaxDepth+1), ErrTooDeep},
		{"at the depth limit", strings.Repeat("[", MaxDepth) + strings.Repeat("]", MaxDepth), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckDuplicateKeys([]byte(tc.in))
			if tc.want == nil && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
	if err := CheckDuplicateKeys([]byte(`{"a":`)); err == nil {
		t.Fatal("truncated input accepted")
	}
	if err := CheckDuplicateKeys([]byte(`{"a" 1}`)); err == nil {
		t.Fatal("malformed input accepted")
	}
}

func TestStripEmptyChaos(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
		err  error
	}{
		{"absent is unchanged", `{ "baseline": {"name":"g"} }`, `{ "baseline": {"name":"g"} }`, nil},
		{"empty object is removed", `{"chaos":{},"baseline":{"name":"g"}}`, `{"baseline":{"name":"g"}}`, nil},
		{"empty object with whitespace", `{"chaos": { } ,"traffic":{}}`, `{"traffic":{}}`, nil},
		{"html characters kept", `{"chaos":{},"baseline":{"name":"<&>"}}`, `{"baseline":{"name":"<&>"}}`, nil},
		{"null", `{"chaos":null}`, "", ErrChaos},
		{"empty faults", `{"chaos":{"faults":[]}}`, "", ErrChaos},
		{"empty name", `{"chaos":{"name":""}}`, "", ErrChaos},
		{"array", `{"chaos":[]}`, "", ErrChaos},
		{"string", `{"chaos":""}`, "", ErrChaos},
		{"false", `{"chaos":false}`, "", ErrChaos},
		{"top-level array", `[]`, "", ErrShape},
		{"top-level null", `null`, "", ErrShape},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Prepare([]byte(tc.in))
			if tc.err != nil {
				if !errors.Is(err, tc.err) {
					t.Fatalf("err = %v, want %v", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestPrepareRefusesDuplicateChaos(t *testing.T) {
	_, err := Prepare([]byte(`{"chaos":{},"chaos":{"faults":[{}]}}`))
	if !errors.Is(err, ErrDuplicateKey) {
		t.Fatalf("err = %v, want %v", err, ErrDuplicateKey)
	}
}
