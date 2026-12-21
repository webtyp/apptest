package apptest

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"webtyp.com/devbrowser"
	"webtyp.com/devbrowser/chromedp"
	"webtyp.com/sitec"
)

// SiteStory is one story of a static site: a page that is only files, with no server of its own and no database.
// Says is the sentence the team reads; Run plays it.
//
//	var TwoSearchesShareAPage = apptest.SiteStory{ID: "H-SELECT-01", Says: "two searches on one screen pick their own option",
//		Run: func(site *apptest.RunningSite) {
//			site.NewSession().OpenScreen("selectsearch.two").ChooseOptionWithText("first", "Option A").ExpectPageText("Option A")
//		}}
type SiteStory struct {
	ID   string
	Says string
	Run  func(site *RunningSite)
}

// RunningSite is the static site up for one story: its files served by a plain file server, and the shared headless
// Chrome. It has no server to stop and no database: a person can only open sessions on it.
type RunningSite struct {
	app *RunningApp // sessions, the Chrome lease and the failure folder; its server and database stay unused
	web *httptest.Server
}

// NewSession opens a fresh browser context on this machine (localhost): the first visitor of the site.
//
// Example: visitor := site.NewSession().OpenHome()
func (r *RunningSite) NewSession() *Session { return r.app.NewSession() }

// NewSessionOnAnotherDevice opens a fresh browser context that reaches the site through this machine's network address.
//
// Example: second := site.NewSessionOnAnotherDevice().OpenHome()
func (r *RunningSite) NewSessionOnAnotherDevice() *Session { return r.app.NewSessionOnAnotherDevice() }

// RunStaticSite builds the site rooted at siteRoot once (its web/browser main and the Web Workers its imports reach, the
// way sitec builds them for production) and plays every story as the subtest TestX/<ID> in parallel up to
// devbrowser.HeadlessSlots(), each in an isolated BrowserContext on the shared headless Chrome. The site is served by
// a file server: no database, no migration, no app server.
//
//	func TestSelectSearch(t *testing.T) { apptest.RunStaticSite(t, ".", TwoSearchesShareAPage) }
func RunStaticSite(t *testing.T, siteRoot string, stories ...SiteStory) {
	t.Helper()
	public, failDir := buildSite(t, siteRoot)
	sem := make(chan struct{}, devbrowser.HeadlessSlots())
	for _, st := range stories {
		st := st
		t.Run(st.ID, func(t *testing.T) {
			t.Parallel()
			sem <- struct{}{}
			defer func() { <-sem }()
			t.Log(st.Says)
			site := startSite(t, public, failDir)
			defer site.stop()
			st.Run(site)
		})
	}
}

// buildSite compiles the site once into a temporary folder and returns it with the folder for failure screenshots.
func buildSite(t *testing.T, siteRoot string) (publicDir, failDir string) {
	t.Helper()
	root, err := filepath.Abs(siteRoot)
	if err != nil {
		t.Fatalf("apptest: site root %s: %v", siteRoot, err)
	}
	publicDir = filepath.Join(t.TempDir(), "public")
	out, err := sitec.BuildWithConfig(sitec.BuildConfig{RootDir: root, Mode: sitec.ModeDev, OutputDir: publicDir})
	if err != nil {
		t.Fatalf("apptest: site build: %v", err)
	}
	if len(out.LargeFiles()) > 0 {
		t.Fatalf("apptest: the site declares large files; apptest does not place them yet")
	}
	if err := out.WriteTo(sitec.NewOsFS()); err != nil {
		t.Fatalf("apptest: site write: %v", err)
	}
	return publicDir, filepath.Join(os.TempDir(), "apptest-failures")
}

// startSite serves publicDir over TLS on a free loopback port (the shared Chrome accepts the test certificate) and
// leases the shared headless Chrome.
func startSite(t *testing.T, publicDir, failDir string) *RunningSite {
	t.Helper()
	listener, err := net.Listen("tcp", loopbackHost+":0")
	if err != nil {
		t.Fatalf("apptest: site port: %v", err)
	}
	web := httptest.NewUnstartedServer(http.FileServer(http.Dir(publicDir)))
	web.Listener = listener
	web.StartTLS()
	port := web.Listener.Addr().String()[strings.LastIndex(web.Listener.Addr().String(), ":")+1:]

	app := &RunningApp{t: t, port: port, base: web.URL, failDir: failDir, logs: &lockedBuffer{}}
	lease, err := devbrowser.AcquireHeadless(context.Background())
	if err != nil {
		web.Close()
		t.Fatalf("apptest: Chrome: %v", err)
	}
	app.lease = lease
	app.browser = lease.Context()
	return &RunningSite{app: app, web: web}
}

// stop closes every session, releases the shared Chrome and stops the file server.
func (r *RunningSite) stop() {
	r.app.stop()
	r.web.Close()
}

// CallPageFunction calls the function the page exposes on window under name, with input as its one text argument, waits
// for its answer (a promise is awaited) and returns it as text. The step fails when the page has no such function or it throws.
//
// Example: reply := visitor.CallPageFunction("renderDocument", `{"title":"Invoice"}`)
func (s *Session) CallPageFunction(name, input string) string {
	s.app.t.Helper()
	var reply string
	s.do("call page function "+name, chromedp.Evaluate(
		`(async function(){var f=window[`+jsString(name)+`];if(typeof f!=="function")throw new Error("the page exposes no function "+`+jsString(name)+`);`+
			`var r=await f(`+jsString(input)+`);return r===undefined||r===null?"":String(r)})()`, &reply, awaitPromise))
	return reply
}
