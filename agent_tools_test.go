//go:build !wasm

package apptest

import "testing"

func TestToolFor_PicksTheOneToolOfTheEntityAndAction(t *testing.T) {
	tools := []pageTool{{Name: "service_catalog.specialty.update"}, {Name: "service_catalog.specialty.delete", AsksFirst: true}}
	if got, ok := toolFor(tools, ".specialty.delete"); !ok || !got.AsksFirst {
		t.Fatalf("want the delete tool, got %+v %v", got, ok)
	}
	if _, ok := toolFor(tools, ".specialty.read"); ok {
		t.Fatal("a tool the screen does not offer is no match")
	}
	twice := append(tools, pageTool{Name: "other_module.specialty.update"})
	if _, ok := toolFor(twice, ".specialty.update"); ok {
		t.Fatal("two tools for the same entity and action are no match: the story would test the wrong one")
	}
}

func TestReadToolResult_TellsAReplyFromARefusal(t *testing.T) {
	text, refused, err := readToolResult(`{"content":[{"type":"text","text":"Done: Pediatría"}],"isError":false}`)
	if err != nil || refused || text != "Done: Pediatría" {
		t.Fatalf("a reply: got %q refused=%v err=%v", text, refused, err)
	}
	text, refused, err = readToolResult(`{"content":[{"type":"text","text":"Which one? Pediatría, Pediatría oncológica"}],"isError":true}`)
	if err != nil || !refused || text != "Which one? Pediatría, Pediatría oncológica" {
		t.Fatalf("a refusal: got %q refused=%v err=%v", text, refused, err)
	}
	if _, _, err := readToolResult(`not json`); err == nil {
		t.Fatal("a result that is not MCP's shape must fail the story, never pass as empty")
	}
}
