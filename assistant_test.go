//go:build !wasm

package apptest

import "testing"

func TestEvalLevel2Threshold(t *testing.T) {
	if got := evalLevel2(10, func(i int) bool { return i != 5 }); got != 9 {
		t.Fatalf("want 9/10 passes, got %d", got)
	}
	if got := evalLevel2(10, func(i int) bool { return i > 2 }); got != 8 {
		t.Fatalf("want 8/10 passes, got %d", got)
	}
}
