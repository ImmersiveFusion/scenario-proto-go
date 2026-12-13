// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

package yamlstrict

import (
	"errors"
	"testing"
)

func TestToJSON(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
		err  error
	}{
		{"mapping keeps order", "b: 1\na: x\n", `{"b":1,"a":"x"}`, nil},
		{"nested", "baseline:\n  name: store\n  services:\n    - id: api\n      resource: {}\n", `{"baseline":{"name":"store","services":[{"id":"api","resource":{}}]}}`, nil},
		{"scalars", "s: \"5\"\ni: 5\nf: 1.5\nb: true\nn: null\nq: '1.5s'\n", `{"s":"5","i":5,"f":1.5,"b":true,"n":null,"q":"1.5s"}`, nil},
		{"yes is a string in YAML 1.2", "v: yes\n", `{"v":"yes"}`, nil},
		{"hex int", "v: 0x1f\n", `{"v":31}`, nil},
		{"big uint", "v: 18446744073709551615\n", `{"v":18446744073709551615}`, nil},
		{"special floats", "a: .nan\nb: .inf\nc: -.inf\n", `{"a":"NaN","b":"Infinity","c":"-Infinity"}`, nil},
		{"html characters", "v: <&>\n", `{"v":"<&>"}`, nil},
		{"explicit str tag", "v: !!str 123\n", "", ErrTag},
		{"non-specific tag", "v: ! 123\n", "", ErrTag},
		{"non-specific tag after a multi-byte character", "\u00e9: ok\nv: ! 123\n", "", ErrTag},
		{"non-specific tag after CRLF", "a: 1\r\nv: ! x\r\n", "", ErrTag},
		{"tag on a mapping", "v: !!map {a: 1}\n", "", ErrTag},
		{"tag on a key", "!!str k: v\n", "", ErrTag},
		{"exclamation inside a plain scalar", "v: hi! there\n", `{"v":"hi! there"}`, nil},
		{"exclamation inside a quoted scalar", "v: '! x'\n", `{"v":"! x"}`, nil},
		{"leading zeros are decimal", "v: 010\n", `{"v":10}`, nil},
		{"plus sign", "v: +12\n", `{"v":12}`, nil},
		{"octal", "v: 0o17\n", `{"v":15}`, nil},
		{"underscores are a string", "v: 1_000\n", `{"v":"1_000"}`, nil},
		{"0b is a string", "v: 0b101\n", `{"v":"0b101"}`, nil},
		{"date is a string", "v: 2001-02-03\n", `{"v":"2001-02-03"}`, nil},
		{"YAML 1.2 floats", "a: .5\nb: 1.\nc: 007.5\nd: -1e3\ne: +1.5E-2\n", `{"a":0.5,"b":1,"c":7.5,"d":-1e3,"e":1.5e-2}`, nil},
		{"not core floats", "a: .\nb: 1.2.3\nc: .e5\n", `{"a":".","b":"1.2.3","c":".e5"}`, nil},
		{"booleans and nulls", "a: True\nb: FALSE\nc: ~\nd: Null\ne:\n", `{"a":true,"b":false,"c":null,"d":null,"e":null}`, nil},
		{"quoted merge key is an ordinary key", "'<<': 1\n", `{"<<":1}`, nil},
		{"byte order mark", "\ufeffa: 1\n", "", ErrShape},
		{"NEL in a plain scalar", "a: x\u0085y\n", "", ErrShape},
		{"LS in a quoted scalar", "a: \"x\u2028y\"\n", "", ErrShape},
		{"PS in a comment", "a: 1 # \u2029\n", "", ErrShape},
		{"not UTF-8", "a: \xff\n", "", ErrShape},
		{"two documents, the second empty of keys", "a: 1\n---\n{}\n", "", ErrShape},
		{"duplicate key", "a: 1\na: 2\n", "", ErrDuplicateKey},
		{"duplicate key spelled two ways", "a: 1\n'a': 2\n", "", ErrDuplicateKey},
		{"nested duplicate key", "x:\n  a: 1\n  a: 2\n", "", ErrDuplicateKey},
		{"anchor", "a: &x 1\nb: 2\n", "", ErrAnchor},
		{"alias", "a: &x 1\nb: *x\n", "", ErrAnchor},
		{"merge key", "base: &b {x: 1}\nc:\n  <<: *b\n", "", ErrAnchor},
		{"merge key without anchor", "c:\n  <<: {x: 1}\n", "", ErrAnchor},
		{"anchor on mapping", "a: &m {x: 1}\n", "", ErrAnchor},
		{"a key is its text", "1: a\n~: b\ntrue: c\n", `{"1":"a","~":"b","true":"c"}`, nil},
		{"complex key", "? [a]\n: b\n", "", ErrTag},
		{"binary", "b: !!binary aGk=\n", "", ErrTag},
		{"custom tag", "v: !thing x\n", "", ErrTag},
		{"two documents", "a: 1\n---\nb: 2\n", "", ErrShape},
		{"empty", "", "", ErrShape},
		{"malformed", "a: [1, 2\n", "", ErrShape},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ToJSON([]byte(tc.in))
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
