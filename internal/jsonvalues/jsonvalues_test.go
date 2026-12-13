// Copyright 2026 ImmersiveFusion
// SPDX-License-Identifier: Apache-2.0

package jsonvalues

import "testing"

func TestExact(t *testing.T) {
	for n, want := range map[string]bool{
		"0": true, "-0": true, "0.0": true, "1e3": true, "1.5": true,
		"9007199254740992": true, "-9007199254740992": true, "9007199254740992.000": true,
		"9007199254740993": false, "-9007199254740993": false, "9007199254740992.0001": false,
		"9007199254740991.9999": true, "900719925474099.2e1": true, "900719925474099.3e1": false,
		"1e15": true, "1e16": false, "0.00001e20": true, "0.00001e21": false, "10e14": true,
		"1e999999999": false, "1e-999999999": true, "0e999999999": true,
		"99999999999999999": false, "1000000000000000": true,
		"not a number": false,
	} {
		if got := exact(n); got != want {
			t.Errorf("exact(%q) = %v, want %v", n, got, want)
		}
	}
}

func TestWhole(t *testing.T) {
	for n, want := range map[string]bool{
		"0": true, "-0": true, "0.0": true, "0e-999999999999": true, "7": true, "1.0": true,
		"1e3": true, "1.5e1": true, "150e-1": true, "1000e-3": true, "123.4500e2": true,
		"1.5": false, "1e-400": false, "1e-9999999999": false, "123.45e1": false, "-1.25e1": false,
		"1e99999999999": true, "not a number": false,
	} {
		if got := whole(n); got != want {
			t.Errorf("whole(%q) = %v, want %v", n, got, want)
		}
	}
}

func TestPatterns(t *testing.T) {
	for s, want := range map[string]bool{
		"0s": true, "1s": true, "1.5s": true, "-1.000000001s": true, "315576000000s": true,
		"+1s": false, ".5s": false, "1.s": false, "01s": false, "1.0000000001s": false,
		"1000000000000s": false, "1s\n": false, "1": false, "1S": false,
	} {
		if got := durationRe.MatchString(s); got != want {
			t.Errorf("duration %q = %v, want %v", s, got, want)
		}
	}
	for s, want := range map[string]bool{
		"": true, "aGk=": true, "aGVsbG8=": true, "aGVs": true,
		"aGk": false, "-_8=": false, "aG k=": false, "aGk=\n": false, "a===": false,
	} {
		if got := base64Re.MatchString(s); got != want {
			t.Errorf("base64 %q = %v, want %v", s, got, want)
		}
	}
}
