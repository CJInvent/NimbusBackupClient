package main

import "testing"

func TestStreamNamesAreOnlyNames(t *testing.T) {
	for _, n := range []string{"Zone.Identifier", "favicon", "a b", "ünïcode"} {
		if err := checkStreamName(n); err != nil {
			t.Errorf("%q refused: %v", n, err)
		}
	}
	for _, n := range []string{"", `\..\..\Windows\Temp\x`, "a/b", "a:b", "a:$DATA", "a\x00b", "a\nb"} {
		if checkStreamName(n) == nil {
			t.Errorf("%q accepted", n)
		}
	}
}
