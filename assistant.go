//go:build !wasm

package apptest

import (
	"os"
	"strings"
	"testing"
	"time"

	"webtyp.com/devbrowser/chromedp"
	"webtyp.com/model"
)

const (
	// EnvAssistantLevel2 enables Level 2 AI stories (real browser model, N=10, passes with ≥9/10, D11).
	EnvAssistantLevel2 = "WEBTYP_AI_LEVEL2"

	level2Trials  = 10
	level2MinPass = 9

	selAssistantTrigger  = ".assistantpanel__trigger"
	selAssistantPanel    = ".assistantpanel__panel"
	selAssistantActivate = ".assistantpanel__activate-btn"
	selAssistantInput    = ".assistantpanel__compose input"
	selAssistantSend     = ".assistantpanel__compose button"
	selAssistantThinking = ".assistantpanel__thinking"
	selAssistantYes      = ".assistantpanel__confirm-yes"
	selAssistantNo       = ".assistantpanel__confirm-no"
)

// AssistantReply represents the assistant's response after AskAssistant, Confirm, or Decline.
type AssistantReply struct {
	s *Session
}

// AskAssistant opens the AI assistant panel on the active screen (activating it on first visit),
// sends text, and waits for the model to finish thinking (D11).
func (s *Session) AskAssistant(text string) *AssistantReply {
	s.app.t.Helper()
	// Open panel if closed.
	s.do("open assistant panel", chromedp.Evaluate(`(function(){
		var p = document.querySelector(`+jsString(selAssistantPanel)+`);
		if (!p || p.getAttribute("data-open") !== "true") {
			var b = document.querySelector(`+jsString(selAssistantTrigger)+`);
			if (b) b.click();
		}
	})()`, nil))

	// Activate screen config if first visit.
	s.do("activate assistant if needed", chromedp.Evaluate(`(function(){
		var act = document.querySelector(`+jsString(selAssistantActivate)+`);
		if (act && act.offsetParent !== null) act.click();
	})()`, nil))

	// Wait for compose input, enter text, and send.
	s.do("ask assistant "+text,
		chromedp.WaitVisible(selAssistantInput, chromedp.ByQuery),
		chromedp.SendKeys(selAssistantInput, text, chromedp.ByQuery),
		chromedp.Click(selAssistantSend, chromedp.ByQuery),
	)
	r := &AssistantReply{s: s}
	r.waitIdle()
	return r
}

// Confirm approves a pending consequential tool call (D12).
func (r *AssistantReply) Confirm() *AssistantReply {
	r.s.app.t.Helper()
	r.s.do("confirm assistant action",
		chromedp.WaitVisible(selAssistantYes, chromedp.ByQuery),
		chromedp.Click(selAssistantYes, chromedp.ByQuery),
	)
	r.waitIdle()
	return r
}

// Decline cancels a pending consequential tool call (D12).
func (r *AssistantReply) Decline() *AssistantReply {
	r.s.app.t.Helper()
	r.s.do("decline assistant action",
		chromedp.WaitVisible(selAssistantNo, chromedp.ByQuery),
		chromedp.Click(selAssistantNo, chromedp.ByQuery),
	)
	r.waitIdle()
	return r
}

// ExpectAgentCalled verifies that the assistant invoked the WebMCP tool for def and action
// by inspecting the [data-tool-call] markers recorded inside the assistant panel.
func (r *AssistantReply) ExpectAgentCalled(def model.Definition, action model.Action) *AssistantReply {
	r.s.app.t.Helper()
	wantSuffix := toolCallSuffix(def, action)
	var called string
	r.s.do("read agent tool calls", chromedp.Evaluate(`(function(){
		var nodes = document.querySelectorAll(`+jsString(selAssistantPanel+" [data-tool-call]")+`);
		var out = [];
		for (var i = 0; i < nodes.length; i++) {
			var name = nodes[i].getAttribute("data-tool-call");
			if (name) out.push(name);
		}
		return out.join("\n");
	})()`, &called))
	for _, line := range strings.Split(called, "\n") {
		if strings.HasSuffix(strings.TrimSpace(line), wantSuffix) {
			return r
		}
	}
	r.s.app.t.Fatalf("apptest: expected agent to call tool ending in %q; recorded calls:\n%s", wantSuffix, called)
	return r
}

func toolCallSuffix(def model.Definition, action model.Action) string {
	return "." + def.Name + "." + action.Verb()
}

func (r *AssistantReply) waitIdle() {
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		var busy bool
		_ = chromedp.Run(r.s.ctx, chromedp.Evaluate(`Boolean(document.querySelector(`+jsString(selAssistantThinking)+`))`, &busy))
		if !busy {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	r.s.app.t.Fatalf("apptest: assistant stayed busy for more than 60s")
}

// RunAssistantLevel2 runs a Level 2 AI story N=10 times and passes when at least 9/10 succeed (D11).
// Skipped unless WEBTYP_AI_LEVEL2=1 is set so fast story suites stay unaffected.
func RunAssistantLevel2(t *testing.T, run func(attempt int) bool) {
	t.Helper()
	if os.Getenv(EnvAssistantLevel2) != "1" {
		t.Skipf("apptest: Level 2 AI story skipped (set %s=1 to run N=%d with real model)", EnvAssistantLevel2, level2Trials)
	}
	passed := evalLevel2(level2Trials, run)
	if passed < level2MinPass {
		t.Fatalf("apptest: Level 2 AI story passed %d/%d (need at least %d/%d)", passed, level2Trials, level2MinPass, level2Trials)
	}
}

func evalLevel2(trials int, run func(attempt int) bool) int {
	passed := 0
	for i := 1; i <= trials; i++ {
		if run(i) {
			passed++
		}
	}
	return passed
}
