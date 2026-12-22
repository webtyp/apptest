package apptest

import (
	"webtyp.com/devbrowser/chromedp"
	"webtyp.com/devbrowser/chromedp/kb"
)

// Keyboard types where the cursor is, as a person does: it never focuses an element first. If the screen left the
// cursor elsewhere (a field that did not get focus), the text goes elsewhere and the story's next check fails — the
// story proves the focus without naming it. Element.Type is the other way: it puts the value into one element.
type Keyboard struct{ s *Session }

// Keyboard is the session's keyboard.
func (s *Session) Keyboard() *Keyboard { return &Keyboard{s: s} }

// Type types text into whatever has the focus.
func (k *Keyboard) Type(text string) {
	k.s.app.t.Helper()
	k.s.do("type "+text+" where the cursor is", chromedp.KeyEvent(text))
}

// Press presses one key ("Enter", "Escape", "Tab") on whatever has the focus.
func (k *Keyboard) Press(key string) {
	k.s.app.t.Helper()
	k.s.do("press "+key+" where the cursor is", chromedp.KeyEvent(keyOf(key)))
}

// keyOf turns a KeyboardEvent key name into what chromedp sends.
func keyOf(key string) string {
	switch key {
	case "Enter":
		return kb.Enter
	case "Escape":
		return kb.Escape
	case "Tab":
		return kb.Tab
	case "Backspace":
		return kb.Backspace
	case "ArrowDown":
		return kb.ArrowDown
	case "ArrowUp":
		return kb.ArrowUp
	}
	return key
}
