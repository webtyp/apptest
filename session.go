package apptest

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"webtyp.com/devbrowser/cdproto/runtime"
	"webtyp.com/devbrowser/cdproto/webauthn"
	"webtyp.com/devbrowser/chromedp"
	"webtyp.com/widget"
)

// Session is one person at the app: a browser context of its own (its own cookies), so two sessions in one story are
// two people at two machines.
type Session struct {
	app           *RunningApp
	ctx           context.Context
	base          string // the app as this session's machine reaches it: through its own relay (net)
	net           *netCut
	scope         string // CSS prefix of the screen on show after OpenScreen: the chassis keeps every screen mounted
	passkeyAuthID webauthn.AuthenticatorID
	errors        []string
}

// NewSession opens a fresh browser context on this machine (localhost): nobody signed in.
func (a *RunningApp) NewSession() *Session {
	a.t.Helper()
	return a.newSession("localhost", loopbackHost)
}

// NewSessionOnAnotherDevice opens a fresh browser context that reaches the app through this machine's network address,
// which the app sees as a second device. Without a network address the story is skipped, never faked.
func (a *RunningApp) NewSessionOnAnotherDevice() *Session {
	a.t.Helper()
	ip := networkAddress()
	if ip == "" {
		a.t.Skip("apptest: this machine has no network address to act as a second device")
	}
	return a.newSession(ip, ip)
}

// newSession opens a browser context whose machine reaches the app at browserHost, through a relay on listenHost that the story can cut.
func (a *RunningApp) newSession(browserHost, listenHost string) *Session {
	a.t.Helper()
	cut, err := newNetCut(listenHost, a.port)
	if err != nil {
		a.t.Fatalf("apptest: network relay: %v", err)
	}
	a.sessMu.Lock()
	a.cuts = append(a.cuts, cut)
	a.sessMu.Unlock()
	base := "https://" + browserHost + ":" + cut.port()
	ctx, cancel := chromedp.NewContext(a.browser, chromedp.WithNewBrowserContext())
	a.sessMu.Lock()
	a.stopSessions = append(a.stopSessions, cancel)
	a.sessMu.Unlock()
	s := &Session{app: a, ctx: ctx, base: base, net: cut}
	chromedp.ListenTarget(ctx, func(ev any) {
		switch e := ev.(type) {
		case *runtime.EventExceptionThrown:
			s.errors = append(s.errors, "exception: "+exceptionText(e.ExceptionDetails))
		case *runtime.EventConsoleAPICalled:
			if e.Type == runtime.APITypeError || e.Type == runtime.APITypeWarning || e.Type == runtime.APITypeLog {
				var parts []string
				for _, arg := range e.Args {
					if arg.Value != nil {
						parts = append(parts, string(arg.Value))
					} else if arg.Description != "" {
						parts = append(parts, arg.Description)
					}
				}
				line := strings.Join(parts, " ")
				if e.Type != runtime.APITypeLog || strings.Contains(line, "panic") || strings.Contains(line, "goroutine") || strings.Contains(line, ".go:") {
					s.errors = append(s.errors, string(e.Type)+": "+line)
				}
			}
		}
	})
	if err := chromedp.Run(ctx); err != nil {
		a.t.Fatalf("apptest: new browser context: %v", err)
	}
	return s
}

// OpenHome loads the app's front door ("/").
func (s *Session) OpenHome() *Session {
	s.app.t.Helper()
	s.do("open /", chromedp.Navigate(s.base+"/"))
	return s
}

// EnablePasskey attaches a virtual CTAP2 platform authenticator with user verification to this session's browser context.
func (s *Session) EnablePasskey() *Session {
	s.app.t.Helper()
	if s.passkeyAuthID != "" {
		return s
	}
	var id webauthn.AuthenticatorID
	s.do("enable passkey", chromedp.ActionFunc(func(ctx context.Context) error {
		if err := webauthn.Enable().Do(ctx); err != nil {
			return err
		}
		var err error
		id, err = webauthn.AddVirtualAuthenticator(&webauthn.VirtualAuthenticatorOptions{
			Protocol:                    webauthn.AuthenticatorProtocolCtap2,
			Transport:                   webauthn.AuthenticatorTransportInternal,
			HasResidentKey:              true,
			HasUserVerification:         true,
			IsUserVerified:              true,
			AutomaticPresenceSimulation: true,
		}).Do(ctx)
		return err
	}))
	s.passkeyAuthID = id
	return s
}

// OpenScreen opens one of the app's screens by its id (view.Screen.ID): the menu links to "#<id>".
func (s *Session) OpenScreen(screenID string) *Session {
	s.app.t.Helper()
	s.do("open screen "+screenID, chromedp.Navigate(s.base+"/#"+screenID))
	// Every screen stays mounted while leaving (layout.Deck); scope to THIS screen's active panel (data-id + data-current)
	// so nested widgets that also use widget.Current (e.g. calendarslider) on a leaving screen can never be matched.
	s.scope = `[data-id="` + screenID + `"][` + widget.Current.Key() + `="` + widget.Current.Value() + `"] `
	s.waitFor("screen "+screenID+" on show", `document.querySelector(`+jsString(s.scope+"*")+`) !== null`)
	return s
}

// ExpectPageText waits until the page shows text (a saved name in a list, a message).
func (s *Session) ExpectPageText(text string) {
	s.app.t.Helper()
	s.waitFor("expect page text "+text, `document.body && document.body.innerText.indexOf(`+jsString(text)+`) >= 0`)
}

// StatusOf asks path of the app with this session's cookies (a GET from the page) and returns the HTTP status: how a
// story checks what the server answers this person, not only what the screen shows.
func (s *Session) StatusOf(path string) int {
	s.app.t.Helper()
	var status int
	ctx, cancel := context.WithTimeout(s.ctx, stepTimeout)
	defer cancel()
	err := chromedp.Run(ctx, chromedp.Evaluate(`fetch(`+jsString(path)+`, {credentials: "same-origin"}).then(r => r.status)`, &status,
		func(p *runtime.EvaluateParams) *runtime.EvaluateParams { return p.WithAwaitPromise(true) }))
	if err != nil {
		s.fail("status of "+path, err.Error())
	}
	return status
}

// ExpectStatus waits until a GET of path with this session's cookies answers want, as when a change another session
// saved (a person deactivated, a role taken away) reaches the server a moment later; fails after the step timeout.
//
// Example: person.ExpectStatus("/api/user/me", http.StatusForbidden)
func (s *Session) ExpectStatus(path string, want int) {
	s.app.t.Helper()
	deadline := time.Now().Add(stepTimeout)
	got := s.StatusOf(path)
	for got != want && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		got = s.StatusOf(path)
	}
	if got != want {
		s.fail("status of "+path, "answered "+strconv.Itoa(got)+", want "+strconv.Itoa(want))
	}
}

// PostStatus sends a JSON POST to path with this session's cookies and returns the HTTP status: how a story verifies
// the server refuses an unauthorized write, not only that the screen hides the button.
func (s *Session) PostStatus(path, jsonBody string) int {
	s.app.t.Helper()
	var status int
	ctx, cancel := context.WithTimeout(s.ctx, stepTimeout)
	defer cancel()
	err := chromedp.Run(ctx, chromedp.Evaluate(
		`fetch(`+jsString(path)+`, {method: "POST", credentials: "same-origin", headers: {"Content-Type": "application/json"}, body: `+jsString(jsonBody)+`}).then(r => r.status)`,
		&status,
		func(p *runtime.EvaluateParams) *runtime.EvaluateParams { return p.WithAwaitPromise(true) }))
	if err != nil {
		s.fail("post status of "+path, err.Error())
	}
	return status
}

// Check ticks the checkbox named after its model field, if it is not ticked yet, and leaves it: the change commits
// as when a person ticks it.
//
// Example: s.Check("is_active")
func (s *Session) Check(field string) *Session {
	s.app.t.Helper()
	sel := s.scope + `input[type="checkbox"][name="` + field + `"]`
	var ok bool
	s.do("check "+field, chromedp.WaitReady(sel, chromedp.ByQuery),
		chromedp.Evaluate(`(function(){var el=document.querySelector(`+jsString(sel)+`);if(!el)return false;if(!el.checked){el.click()}`+
			`el.dispatchEvent(new Event("change",{bubbles:true}));el.blur();return el.checked})()`, &ok))
	if !ok {
		s.fail("check "+field, "the checkbox did not stay ticked")
	}
	return s
}

// Uncheck unticks the checkbox named after its model field, if it is ticked, and leaves it: the change commits as
// when a person unticks it.
//
// Example: s.Uncheck("is_active")
func (s *Session) Uncheck(field string) *Session {
	s.app.t.Helper()
	sel := s.scope + `input[type="checkbox"][name="` + field + `"]`
	var checked bool
	s.do("uncheck "+field, chromedp.WaitReady(sel, chromedp.ByQuery),
		chromedp.Evaluate(`(function(){var el=document.querySelector(`+jsString(sel)+`);if(!el)return true;if(el.checked){el.click()}`+
			`el.dispatchEvent(new Event("change",{bubbles:true}));el.blur();return el.checked})()`, &checked))
	if checked {
		s.fail("uncheck "+field, "the checkbox stayed ticked")
	}
	return s
}

// ChooseOption picks the option at index n (0 = the first) of the select named field and leaves it, as a person
// choosing from a list does; the commit fires on the change. Waits until the select has at least n+1 options
// (options loaded from the server arrive asynchronously).
//
// Example: s.ChooseOption("device_id", 1)
func (s *Session) ChooseOption(field string, n int) *Session {
	s.app.t.Helper()
	sel := s.scope + `select[name="` + field + `"]`
	s.waitFor("wait for option "+itoa(n)+" of "+field,
		`(function(){var el=document.querySelector(`+jsString(sel)+`);return !!el && el.options.length>`+itoa(n)+`})()`)
	var ok bool
	s.do("choose option "+itoa(n)+" of "+field,
		chromedp.Evaluate(`(function(){var el=document.querySelector(`+jsString(sel)+`);if(!el||el.options.length<=`+itoa(n)+`)return false;`+
			`el.selectedIndex=`+itoa(n)+`;el.dispatchEvent(new Event("input",{bubbles:true}));el.dispatchEvent(new Event("change",{bubbles:true}));el.blur();return true})()`, &ok))
	if !ok {
		s.fail("choose option "+itoa(n)+" of "+field, "no such option")
	}
	return s
}

// ChooseOptionWithText picks the option of the select named field whose visible text is text and leaves it, as
// ChooseOption does; waits until that option arrives, because options loaded from the server arrive asynchronously.
//
// Example: s.ChooseOptionWithText("service_id", "Panendoscopía")
func (s *Session) ChooseOptionWithText(field, text string) *Session {
	s.app.t.Helper()
	sel := s.scope + `select[name="` + field + `"]`
	t := jsString(text)
	s.waitFor("wait for "+text+" in "+field,
		`(function(){var el=document.querySelector(`+jsString(sel)+`);return !!el && Array.prototype.some.call(el.options,function(o){return o.text.trim()===`+t+`})})()`)
	var ok bool
	s.do("choose "+t+" in "+field,
		chromedp.Evaluate(`(function(){var el=document.querySelector(`+jsString(sel)+`);if(!el)return false;`+
			`var i=Array.prototype.findIndex.call(el.options,function(o){return o.text.trim()===`+t+`});if(i<0)return false;`+
			`el.selectedIndex=i;el.dispatchEvent(new Event("input",{bubbles:true}));el.dispatchEvent(new Event("change",{bubbles:true}));el.blur();return true})()`, &ok))
	if !ok {
		s.fail("choose "+t+" in "+field, "no such option")
	}
	return s
}

// FillField types text into the form field named after its model field (form renders name=<field>) and leaves the
// field, as a person moving on to the next one does: that is the commit forms save on. A time, date or color field gets
// its value the way the browser's picker leaves it (HH:MM, YYYY-MM-DD, #RRGGBB): typing into one depends on the
// browser's locale, and a color picker takes no typing at all.
func (s *Session) FillField(field, text string) *Session {
	s.app.t.Helper()
	sel := s.scope + `[name="` + field + `"]`
	var picker bool
	s.do("fill "+field, chromedp.WaitVisible(sel, chromedp.ByQuery),
		chromedp.Evaluate(`(function(){var el=document.querySelector(`+jsString(sel)+`);return !!el && /^(time|date|datetime-local|month|week|color)$/.test(el.type)})()`, &picker))
	if picker {
		s.do("fill "+field, chromedp.Evaluate(`(function(){var el=document.querySelector(`+jsString(sel)+`);el.focus();el.value=`+jsString(text)+`;`+
			`el.dispatchEvent(new Event("input",{bubbles:true}));el.dispatchEvent(new Event("change",{bubbles:true}));el.blur()})()`, nil))
		return s
	}
	s.do("fill "+field, chromedp.SendKeys(sel, text, chromedp.ByQuery),
		chromedp.Evaluate(`(function(){var el=document.querySelector(`+jsString(sel)+`);if(el){el.dispatchEvent(new Event("change",{bubbles:true}));el.blur()}})()`, nil))
	return s
}

// File is one file a person chooses: its name and its bytes.
type File struct {
	Name    string
	Content []byte
}

// ChooseFiles picks files for the file field named after its model field, all at once, as a person does in the
// browser's file dialog: the browser gets a real file per File, and the form reacts as to any files chosen together.
//
// Example: doc.ChooseFiles(clinicalencounter.Attachment_.File, apptest.File{Name: "informe.pdf", Content: report})
func (s *Session) ChooseFiles(field string, files ...File) *Session {
	s.app.t.Helper()
	dir := s.app.t.TempDir()
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = filepath.Join(dir, f.Name)
		if err := os.WriteFile(paths[i], f.Content, 0o600); err != nil {
			s.app.t.Fatalf("apptest: choose file %s: %v", f.Name, err)
		}
	}
	sel := s.scope + `input[type="file"][name="` + field + `"]`
	s.do("choose files "+field, chromedp.SetUploadFiles(sel, paths, chromedp.ByQuery))
	return s
}

// Submit presses the submit button of the form on screen.
func (s *Session) Submit() *Session {
	s.app.t.Helper()
	s.do("submit", chromedp.WaitVisible(submitButton, chromedp.ByQuery), chromedp.Click(submitButton, chromedp.ByQuery))
	return s
}

const submitButton = `[type="submit"]`

// Find points at every element wearing the widget class c (a component's typed class, never a hand-written selector).
func (s *Session) Find(c widget.Class) *Element {
	return &Element{s: s, sel: s.scope + "." + string(c), what: string(c)}
}

// FindRole points at every element with the accessibility role (option, tab, menuitem…): what a screen reader announces.
func (s *Session) FindRole(role string) *Element {
	return &Element{s: s, sel: s.scope + `[role="` + role + `"]`, what: "role " + role}
}

// FindButton points at the button named name (a control's own name attribute, e.g. crudview's "cv-crudtoggle").
func (s *Session) FindButton(name string) *Element {
	return &Element{s: s, sel: s.scope + `button[name="` + name + `"]`, what: "button " + name}
}

// FindField points at the form field named after its model field.
func (s *Session) FindField(field string) *Element {
	return &Element{s: s, sel: s.scope + `[name="` + field + `"]`, what: "field " + field}
}

// Element is what a story looks for on screen.
type Element struct {
	s         *Session
	parent    *Element // optional: when set, query runs inside parent.js() instead of document
	sel, what string
	idx       int    // which match the actions act on: 0 = the first (Nth)
	text      string // only matches whose visible text contains it (WithText); "" = any
}

// WithAttr keeps only elements whose attribute attr equals value (e.g. a calendar cell's data-date).
//
// Example: s.Find(calendarslider.NameCalendarSlider.Class(calendarslider.PartDay)).WithAttr("data-date", "2026-11-30").Child(clsDayButton).Click()
func (e *Element) WithAttr(attr, value string) *Element {
	n := *e
	n.sel = e.sel + `[` + attr + `="` + value + `"]`
	n.what = e.what + `[` + attr + `=` + value + `]`
	return &n
}

// Child narrows the search to descendants wearing the widget class c inside e (preserving e's own WithText/Nth match).
func (e *Element) Child(c widget.Class) *Element {
	return &Element{
		s:      e.s,
		parent: e,
		sel:    "." + string(c),
		what:   e.what + " > " + string(c),
	}
}

// WithText keeps only the such elements whose visible text contains text: the option of a list named after a person.
//
// Example: s.Find(selectsearch.ClsSsOption).WithText("Dra. Ana Rojas").Click()
func (e *Element) WithText(text string) *Element {
	n := *e
	n.text = text
	n.what = e.what + " «" + text + "»"
	return &n
}

// Nth points at the i-th such element (0 = the first), for a row of look-alike controls with no name of their own,
// such as the steps of a step indicator.
//
// Example: s.Find(stepindicator.ClsStep).Nth(2).Click()
func (e *Element) Nth(i int) *Element {
	n := *e
	n.idx = i
	n.what = e.what + " #" + itoa(i)
	return &n
}

// jsAll is the JavaScript array of every element that matches e (respects parent, WithAttr and WithText; not Nth).
func (e *Element) jsAll() string {
	filter := ""
	if e.text != "" {
		filter = `.filter(function(x){return x.innerText.indexOf(` + jsString(e.text) + `)>=0})`
	}
	if e.parent != nil {
		return `(function(){var p=` + e.parent.js() + `;if(!p)return [];return Array.from(p.querySelectorAll(` + jsString(e.sel) + `))` + filter + `})()`
	}
	return `Array.from(document.querySelectorAll(` + jsString(e.sel) + `))` + filter
}

// js is the JavaScript expression of the element the actions act on (undefined when there is no such match).
func (e *Element) js() string {
	return e.jsAll() + `[` + itoa(e.idx) + `]`
}

// ExpectVisible waits until the matched element is on screen (respects WithText, Nth, WithAttr, Child).
func (e *Element) ExpectVisible() {
	e.s.app.t.Helper()
	e.s.waitFor("expect visible "+e.what, `(function(){var el=`+e.js()+`;return !!el && el.getClientRects().length > 0})()`)
}

// ExpectGone waits until no such element is visible on the page (respects WithText, Nth, WithAttr, Child).
func (e *Element) ExpectGone() {
	e.s.app.t.Helper()
	e.s.waitFor("expect gone "+e.what, `(function(){var el=`+e.js()+`;return !el || el.getClientRects().length === 0})()`)
}

// ExpectCount waits until exactly n such elements are on the page.
func (e *Element) ExpectCount(n int) {
	e.s.app.t.Helper()
	e.s.waitFor("expect "+itoa(n)+" × "+e.what, e.jsAll()+`.length === `+itoa(n))
}

// ExpectAtLeast waits until n or more such elements are on the page.
func (e *Element) ExpectAtLeast(n int) {
	e.s.app.t.Helper()
	e.s.waitFor("expect at least "+itoa(n)+" × "+e.what, e.jsAll()+`.length >= `+itoa(n))
}

// ExpectSomeText waits until the first such element shows non-empty text (a message the app wrote).
func (e *Element) ExpectSomeText() {
	e.s.app.t.Helper()
	e.s.waitFor("expect text in "+e.what, `(function(){var el=`+e.js()+`;return !!el && el.innerText.trim() !== ""})()`)
}

// ExpectValue waits until the form control (input, textarea, select) holds value want.
func (e *Element) ExpectValue(want string) {
	e.s.app.t.Helper()
	e.s.waitFor("expect value "+want+" in "+e.what, `(function(){var el=`+e.js()+`;return !!el && el.value === `+jsString(want)+`})()`)
}

// ExpectState waits until the first such element carries the widget state st (widget.Open, widget.Selected…): the
// control finished reacting, so the next step does not race its redraw.
func (e *Element) ExpectState(st widget.State) {
	e.s.app.t.Helper()
	e.s.waitFor("expect "+e.what+" "+st.Key(), `(function(){var el=`+e.js()+`;return !!el && el.getAttribute(`+jsString(st.Key())+`) === `+jsString(st.Value())+`})()`)
}

// ExpectNotState waits until the element exists and does not carry the state: what a person sees when it is off.
func (e *Element) ExpectNotState(st widget.State) {
	e.s.app.t.Helper()
	e.s.waitFor("expect "+e.what+" not "+st.Key(), `(function(){var el=`+e.js()+`;return !!el && el.getAttribute(`+jsString(st.Key())+`) !== `+jsString(st.Value())+`})()`)
}

// ExpectAttr waits until the element carries the attribute with the value (aria-expanded, aria-selected, href…).
func (e *Element) ExpectAttr(name, want string) {
	e.s.app.t.Helper()
	e.s.waitFor("expect "+e.what+" "+name+"="+want, `(function(){var el=`+e.js()+`;return !!el && el.getAttribute(`+jsString(name)+`) === `+jsString(want)+`})()`)
}

// ExpectNoAttr waits until the element exists and does not carry the attribute (a locked header has no tabindex).
func (e *Element) ExpectNoAttr(name string) {
	e.s.app.t.Helper()
	e.s.waitFor("expect "+e.what+" without "+name, `(function(){var el=`+e.js()+`;return !!el && !el.hasAttribute(`+jsString(name)+`)})()`)
}

// ExpectFocused waits until the element is the one the keyboard is on.
func (e *Element) ExpectFocused() {
	e.s.app.t.Helper()
	e.s.waitFor("expect "+e.what+" focused", `(function(){var el=`+e.js()+`;return !!el && document.activeElement === el})()`)
}

// IsVisible answers now, without waiting, whether the element is on screen: for a driver that opens a list only
// when it is closed. A story checks with ExpectVisible, which waits.
func (e *Element) IsVisible() bool {
	e.s.app.t.Helper()
	var ok bool
	ctx, cancel := context.WithTimeout(e.s.ctx, stepTimeout)
	defer cancel()
	if err := chromedp.Run(ctx, chromedp.Evaluate(`(function(){var el=`+e.js()+`;return !!el && el.getClientRects().length > 0})()`, &ok)); err != nil {
		e.s.fail("look at "+e.what, err.Error())
	}
	return ok
}

// Count is how many such elements the page has right now.
func (e *Element) Count() int {
	e.s.app.t.Helper()
	var n int
	ctx, cancel := context.WithTimeout(e.s.ctx, stepTimeout)
	defer cancel()
	if err := chromedp.Run(ctx, chromedp.Evaluate(e.jsAll()+`.length`, &n)); err != nil {
		e.s.fail("count "+e.what, err.Error())
	}
	return n
}

// Click clicks the first such element. It clicks the element itself, not a screen point: a screen slides in when it
// opens, and a click at coordinates during the slide lands on whatever is there at that moment. It first moves the
// keyboard focus to it, as a mouse press on a button does in Chrome: a bare el.click() leaves focus where it was, and a
// story then passes where a person loses focus (a field opened from a menu whose button takes the focus back).
func (e *Element) Click() {
	e.s.app.t.Helper()
	var ok bool
	e.s.waitFor("wait for "+e.what, `(function(){var el=`+e.js()+`;return !!el && el.getClientRects().length > 0})()`)
	e.s.do("click "+e.what,
		chromedp.Evaluate(`(function(){var el=`+e.js()+`;if(!el)return false;if(el.focus)el.focus({preventScroll:true});el.click();return true})()`, &ok))
	if !ok {
		e.s.fail("click "+e.what, "element gone before the click")
	}
}

// Search writes query into the input element and presses Enter, as a person typing in a searchbar does.
func (e *Element) Search(query string) {
	e.s.app.t.Helper()
	e.s.waitFor("wait for "+e.what, `(function(){var el=`+e.js()+`;return !!el && el.getClientRects().length > 0})()`)
	e.s.do("search "+query,
		chromedp.Evaluate(`(function(){var el=`+e.js()+`;if(!el)return;el.focus();el.value=`+jsString(query)+`;`+
			`el.dispatchEvent(new Event("input",{bubbles:true}));`+
			`el.dispatchEvent(new KeyboardEvent("keydown",{key:"Enter",code:"Enter",bubbles:true}));`+
			`el.dispatchEvent(new Event("change",{bubbles:true}))})()`, nil))
}

// Type writes text into the input element as a person typing does (an input event, no Enter, no leaving the field).
func (e *Element) Type(text string) {
	e.s.app.t.Helper()
	e.s.waitFor("wait for "+e.what, `(function(){var el=`+e.js()+`;return !!el && el.getClientRects().length > 0})()`)
	e.s.do("type "+text,
		chromedp.Evaluate(`(function(){var el=`+e.js()+`;if(!el)return;el.focus();el.value=`+jsString(text)+`;el.dispatchEvent(new Event("input",{bubbles:true}))})()`, nil))
}

// Press presses a key (its KeyboardEvent key: "Enter", "Escape", "ArrowRight") on the element, as a person at the keyboard does.
func (e *Element) Press(key string) {
	e.s.app.t.Helper()
	e.s.waitFor("wait for "+e.what, `(function(){var el=`+e.js()+`;return !!el && el.getClientRects().length > 0})()`)
	e.s.do("press "+key,
		chromedp.Evaluate(`(function(){var el=`+e.js()+`;if(!el)return;el.focus();el.dispatchEvent(new KeyboardEvent("keydown",{key:`+jsString(key)+`,code:`+jsString(key)+`,bubbles:true}))})()`, nil))
}

// do runs actions with the step timeout; on failure it saves a screenshot and the page's console errors and fails.
func (s *Session) do(step string, actions ...chromedp.Action) {
	s.app.t.Helper()
	ctx, cancel := context.WithTimeout(s.ctx, stepTimeout)
	defer cancel()
	if err := chromedp.Run(ctx, actions...); err != nil {
		s.fail(step, err.Error())
	}
}

// waitFor polls the boolean JS expression until it is true or the step times out.
func (s *Session) waitFor(step, expr string) {
	s.app.t.Helper()
	deadline := time.Now().Add(stepTimeout)
	for {
		var ok bool
		ctx, cancel := context.WithTimeout(s.ctx, stepTimeout)
		err := chromedp.Run(ctx, chromedp.Evaluate(expr, &ok, awaitPromise)) // an expression may answer a promise
		cancel()
		if err == nil && ok {
			return
		}
		if time.Now().After(deadline) {
			reason := "timed out"
			if err != nil {
				reason = err.Error()
			}
			s.fail(step, reason)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// fail records what the page looked like: a PNG named after the story, the URL and the visible text.
func (s *Session) fail(step, reason string) {
	t := s.app.t
	t.Helper()
	var png []byte
	var url, text string
	ctx, cancel := context.WithTimeout(s.ctx, stepTimeout)
	_ = chromedp.Run(ctx, chromedp.Location(&url), chromedp.Evaluate(`document.body ? document.body.innerText : ""`, &text), chromedp.FullScreenshot(&png, 80))
	cancel()
	shot := ""
	if len(png) > 0 && os.MkdirAll(s.app.failDir, 0o755) == nil {
		shot = filepath.Join(s.app.failDir, strings.ReplaceAll(t.Name(), "/", "_")+".png")
		_ = os.WriteFile(shot, png, 0o644)
	}
	errLog := ""
	if len(s.errors) > 0 {
		errLog = "\nbrowser console:\n" + strings.Join(s.errors, "\n")
	}
	t.Fatalf("step %q failed: %s\nurl: %s\nscreenshot: %s%s\npage text:\n%s", step, reason, url, shot, errLog, text)
}

func jsString(s string) string {
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), "'", `\'`) + "'"
}

func itoa(n int) string { return strconv.Itoa(n) }

// exceptionText is what a story prints for an uncaught browser exception: the browser's own text says only «Uncaught»,
// the thrown value's description carries the message and the stack.
func exceptionText(d *runtime.ExceptionDetails) string {
	if d.Exception != nil && d.Exception.Description != "" {
		return d.Text + " " + d.Exception.Description
	}
	return d.Text
}
