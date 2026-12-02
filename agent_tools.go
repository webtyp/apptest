//go:build !wasm

package apptest

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"webtyp.com/devbrowser/cdproto/runtime"
	"webtyp.com/devbrowser/chromedp"
	"webtyp.com/model"
)

// agentToolsSettle is how long ExpectNoAgentTools watches the page: tools register a moment after the screen shows.
const agentToolsSettle = 1500 * time.Millisecond

// pageTool is one tool the open screen registered in the browser's WebMCP (document.modelContext.getTools).
type pageTool struct {
	Name      string `json:"name"`
	AsksFirst bool   `json:"asksFirst"`
}

// AgentToolReply is what one agent tool answered on the open screen.
type AgentToolReply struct {
	s       *Session
	tool    string
	text    string
	refused bool
}

// CallAgentTool runs, on the open screen, the tool an AI agent has for action on def, as a browser agent does
// (document.modelContext.executeTool), without a model: level 1 of the AI stories. input is the agent's flat
// arguments, with records and values named as a person says them, never ids.
//
// Example: s.OpenScreen("service_catalog.specialties").
//
//	CallAgentTool(servicecatalog.SpecialtyModel, model.Update, `{"which":"Pediatría","tone":"verde"}`).
//	ExpectReply("Pediatría")
func (s *Session) CallAgentTool(def model.Definition, action model.Action, input string) *AgentToolReply {
	s.app.t.Helper()
	tool := s.waitForAgentTool(def, action)
	var raw string
	ctx, cancel := context.WithTimeout(s.ctx, stepTimeout)
	defer cancel()
	err := chromedp.Run(ctx, chromedp.Evaluate(`(async () => {
		const tool = (await document.modelContext.getTools()).find(t => t.name === `+jsString(tool.Name)+`);
		const result = await document.modelContext.executeTool(tool, JSON.parse(`+jsString(input)+`));
		return typeof result === "string" ? result : JSON.stringify(result);
	})()`, &raw, awaitPromise))
	if err != nil {
		s.fail("call agent tool "+tool.Name, err.Error())
	}
	text, refused, err := readToolResult(raw)
	if err != nil {
		s.fail("call agent tool "+tool.Name, err.Error())
	}
	return &AgentToolReply{s: s, tool: tool.Name, text: text, refused: refused}
}

// ExpectReply checks the tool did what it was asked and its answer contains text (a record's name, «Done»).
func (r *AgentToolReply) ExpectReply(text string) *Session {
	r.s.app.t.Helper()
	if r.refused || !strings.Contains(r.text, text) {
		r.s.fail("agent tool "+r.tool+" replies "+text, "it answered refused="+boolText(r.refused)+": "+r.text)
	}
	return r.s
}

// ExpectRefused checks the tool changed nothing and its answer says why with text («which one», «permission»).
func (r *AgentToolReply) ExpectRefused(text string) *Session {
	r.s.app.t.Helper()
	if !r.refused || !strings.Contains(r.text, text) {
		r.s.fail("agent tool "+r.tool+" refuses with "+text, "it answered refused="+boolText(r.refused)+": "+r.text)
	}
	return r.s
}

// ExpectAgentToolAsksFirst checks the open screen offers the tool for action on def marked to be confirmed by the
// person before it runs (WebMCP consequentialHint, model.Definition.AgentAsksFirst).
func (s *Session) ExpectAgentToolAsksFirst(def model.Definition, action model.Action) *Session {
	s.app.t.Helper()
	if tool := s.waitForAgentTool(def, action); !tool.AsksFirst {
		s.fail("agent tool "+tool.Name+" asks first", "it runs without asking the person")
	}
	return s
}

// ExpectNoAgentTools checks the open screen offers no tool to an AI agent, watching the page for a moment because
// tools register just after the screen shows.
func (s *Session) ExpectNoAgentTools() *Session {
	s.app.t.Helper()
	deadline := time.Now().Add(agentToolsSettle)
	for time.Now().Before(deadline) {
		if tools := s.agentToolsOnPage(); len(tools) > 0 {
			s.fail("no agent tools", "the screen offers "+toolNames(tools))
		}
		time.Sleep(100 * time.Millisecond)
	}
	return s
}

// waitForAgentTool waits until the open screen registered the tool for action on def.
func (s *Session) waitForAgentTool(def model.Definition, action model.Action) pageTool {
	s.app.t.Helper()
	suffix := "." + def.Name + "." + action.Verb()
	deadline := time.Now().Add(stepTimeout)
	for {
		tools := s.agentToolsOnPage()
		tool, ok := toolFor(tools, suffix)
		if ok {
			return tool
		}
		if time.Now().After(deadline) {
			s.fail("find agent tool *"+suffix, "the screen offers: "+toolNames(tools))
			return pageTool{}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// agentToolsOnPage is every tool registered in the browser's WebMCP now; none when the page has no WebMCP yet.
func (s *Session) agentToolsOnPage() []pageTool {
	s.app.t.Helper()
	var tools []pageTool
	ctx, cancel := context.WithTimeout(s.ctx, stepTimeout)
	defer cancel()
	err := chromedp.Run(ctx, chromedp.Evaluate(`(async () => {
		if (!document.modelContext) return [];
		return (await document.modelContext.getTools()).map(t => ({
			name: t.name, asksFirst: !!(t.annotations && t.annotations.consequentialHint)}));
	})()`, &tools, awaitPromise))
	if err != nil {
		s.fail("read agent tools", err.Error())
	}
	return tools
}

func awaitPromise(p *runtime.EvaluateParams) *runtime.EvaluateParams { return p.WithAwaitPromise(true) }

// toolFor is the one tool whose name ends in suffix (".<entity>.<verb>"); none or several is no match.
func toolFor(tools []pageTool, suffix string) (pageTool, bool) {
	var found []pageTool
	for _, t := range tools {
		if strings.HasSuffix(t.Name, suffix) {
			found = append(found, t)
		}
	}
	if len(found) != 1 {
		return pageTool{}, false
	}
	return found[0], true
}

// readToolResult reads a tool's result in MCP's shape ({content: [{type: "text", text}], isError}).
func readToolResult(raw string) (text string, refused bool, err error) {
	var result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return "", false, err
	}
	var parts []string
	for _, c := range result.Content {
		if c.Type == "text" {
			parts = append(parts, c.Text)
		}
	}
	return strings.Join(parts, "\n"), result.IsError, nil
}

func toolNames(tools []pageTool) string {
	if len(tools) == 0 {
		return "nothing"
	}
	names := make([]string, len(tools))
	for i, t := range tools {
		names[i] = t.Name
	}
	return strings.Join(names, ", ")
}

func boolText(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
