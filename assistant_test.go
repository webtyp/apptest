//go:build !wasm

package apptest

import (
	"testing"

	"webtyp.com/model"
)

func TestEvalLevel2Threshold(t *testing.T) {
	if got := evalLevel2(10, func(i int) bool { return i != 5 }); got != 9 {
		t.Fatalf("want 9/10 passes, got %d", got)
	}
	if got := evalLevel2(10, func(i int) bool { return i > 2 }); got != 8 {
		t.Fatalf("want 8/10 passes, got %d", got)
	}
}

func TestToolCallSuffixUsesVerb(t *testing.T) {
	def := model.Definition{Name: "specialty"}
	if got := toolCallSuffix(def, model.Update); got != ".specialty.update" {
		t.Fatalf("toolCallSuffix(Update) = %q, want .specialty.update", got)
	}
	if got := toolCallSuffix(def, model.Create); got != ".specialty.create" {
		t.Fatalf("toolCallSuffix(Create) = %q, want .specialty.create", got)
	}
	if got := toolCallSuffix(def, model.Delete); got != ".specialty.delete" {
		t.Fatalf("toolCallSuffix(Delete) = %q, want .specialty.delete", got)
	}
}
