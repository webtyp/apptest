---
PLAN: "feat: a story can cut one machine's network and stop or restart the app's server"
EXECUTOR: jules
REVIEWER: none
---

> Read AGENTS.md at the repo root before any change.
> **Finish by yourself:** when the delivery check passes, commit, push and open the pull request. Never ask whether to
> proceed or finalize — nobody answers, and a session that waits ends without your work.

# apptest — cut the network, stop and restart the server (offline-first F0)

Master: `veltylabs/mjosefa-cms/docs/OFFLINE_FIRST_MASTER_PLAN.md` (D7, D8). This file is `docs/PLAN_OFFLINE.md`
because `docs/PLAN.md` belongs to another wave still in review: **do not touch `docs/PLAN.md`**.

## Why

The offline stories (H-SYNC-01 in `dbsync`, H-ENCOUNTER-10 in `clinical_encounter`) need two steps `apptest` lacks:
a person's machine loses its network while the server keeps running, and the server goes down or restarts (an
update) while the person keeps typing. A story never takes a shortcut around a step it cannot do: the step is added
here.

## Tools

```bash
go install webtyp.com/devflow/cmd/gotest@latest
export PATH="$PATH:$(go env GOPATH)/bin"
```

Environment: `GOPRIVATE=webtyp.com/*,github.com/veltylabs/*`, `GOFLAGS=-mod=mod`. No new dependency: only the
standard library (`net`, `io`, `sync`) — this package is test tooling that runs on the developer machine, so stdlib is
legitimate here; do NOT replace it with `webtyp/*` packages.

## Ecosystem search

- Chrome's own offline switch (`network.emulateNetworkConditions` over CDP) applies to the page target only: the
  service worker and its fetches keep the network, so a PWA would never look offline. **Rejected.**
- `RunningApp.stop` already kills the server; nothing restarts it. **Extend** (`launch`/`halt`).
- Nothing in `webtyp` relays TCP. **New**, unexported (`netCut`): the public surface is four methods.

## Design gate

1. **Prior art:** Toxiproxy and Chaos Mesh cut networks with a TCP proxy between client and server; Playwright's
   `context.setOffline` is the browser switch rejected above.
2. **Novice-name test:** `LoseNetwork`, `RegainNetwork`, `StopServer`, `StartServer`, `RestartServer` say what a
   person sees.
3. **Complexity ledger:** +5 methods, +1 unexported type; every session now reaches the app through its own relay
   (its base URL carries the relay's port instead of the server's).
4. **Where it belongs:** `apptest` drives the app and the browser; the steps are story steps.
5. **What it deletes:** the inline server start in `builtApp.start` and the kill in `stop` (moved to `launch`/`halt`).

## Public API added

| Symbol | Signature | Says |
|---|---|---|
| `(*Session).LoseNetwork` | `func (s *Session) LoseNetwork() *Session` | this person's machine has no network |
| `(*Session).RegainNetwork` | `func (s *Session) RegainNetwork() *Session` | the network is back |
| `(*RunningApp).StopServer` | `func (a *RunningApp) StopServer()` | the server crashed (process killed; database kept) |
| `(*RunningApp).StartServer` | `func (a *RunningApp) StartServer()` | the server is back, same port and database |
| `(*RunningApp).RestartServer` | `func (a *RunningApp) RestartServer()` | an update: stop, then start |

## Stage 1 — the relay (`netcut.go`, new) and its tests (`netcut_test.go`, new)

Write the tests first; they must fail to compile until the type exists. Then the type. Both files exactly:

```go
package apptest

import (
	"bufio"
	"net"
	"testing"
	"time"
)

// echoServer answers every line it reads with the same line; it stands in for the app's server.
func echoServer(t *testing.T) (port string) {
	t.Helper()
	ln, err := net.Listen("tcp", loopbackHost+":0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				r := bufio.NewReader(conn)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						conn.Close()
						return
					}
					conn.Write([]byte(line))
				}
			}()
		}
	}()
	_, port, _ = net.SplitHostPort(ln.Addr().String())
	return port
}

// roundTrip sends one line through the relay and reports whether the same line came back.
func roundTrip(conn net.Conn) bool {
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte("hola\n")); err != nil {
		return false
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	return err == nil && line == "hola\n"
}

func TestNetCut_CutDropsOpenConnectionsAndRefusesNewOnes(t *testing.T) {
	relay, err := newNetCut(loopbackHost, echoServer(t))
	if err != nil {
		t.Fatal(err)
	}
	defer relay.cut()
	open, err := net.Dial("tcp", relay.listen)
	if err != nil {
		t.Fatal(err)
	}
	if !roundTrip(open) {
		t.Fatal("before the cut the relay must carry the line")
	}
	relay.cut()
	if roundTrip(open) {
		t.Fatal("a connection open before the cut must drop")
	}
	if conn, err := net.Dial("tcp", relay.listen); err == nil {
		conn.Close()
		t.Fatal("a new connection during the cut must be refused")
	}
}

func TestNetCut_RestoreOpensTheSameAddressAgain(t *testing.T) {
	relay, err := newNetCut(loopbackHost, echoServer(t))
	if err != nil {
		t.Fatal(err)
	}
	defer relay.cut()
	port := relay.port()
	relay.cut()
	if err := relay.restore(); err != nil {
		t.Fatal(err)
	}
	if relay.port() != port {
		t.Fatalf("restore moved the relay from port %s to %s", port, relay.port())
	}
	conn, err := net.Dial("tcp", relay.listen)
	if err != nil {
		t.Fatalf("after restore the relay must accept: %v", err)
	}
	defer conn.Close()
	if !roundTrip(conn) {
		t.Fatal("after restore the relay must carry the line")
	}
}

func TestNetCut_ServerDownClosesTheConnection(t *testing.T) {
	ln, err := net.Listen("tcp", loopbackHost+":0")
	if err != nil {
		t.Fatal(err)
	}
	_, deadPort, _ := net.SplitHostPort(ln.Addr().String())
	ln.Close() // nothing listens there any more: the server is down
	relay, err := newNetCut(loopbackHost, deadPort)
	if err != nil {
		t.Fatal(err)
	}
	defer relay.cut()
	conn, err := net.Dial("tcp", relay.listen)
	if err != nil {
		t.Fatalf("the relay itself must accept while the server is down: %v", err)
	}
	defer conn.Close()
	if roundTrip(conn) {
		t.Fatal("with the server down the connection must close without an answer")
	}
}
```

```go
package apptest

import (
	"io"
	"net"
	"sync"
)

// netCut is the network between one session's machine and the app: a TCP relay a story can cut and restore. Cutting
// it drops every open connection (page, service worker, server-sent events) and refuses new ones, as a pulled cable
// does; the app and every other session keep running.
type netCut struct {
	listen string // host:port the session's browser reaches
	target string // host:port of the app's server
	mu     sync.Mutex
	ln     net.Listener // nil while cut
	conns  []net.Conn
}

// newNetCut opens a relay on host (a free port) towards the app's server on host:targetPort. The relay dials the
// same host it listens on, so the app sees the session's machine by the address it used (loopback or network).
func newNetCut(host, targetPort string) (*netCut, error) {
	ln, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		return nil, err
	}
	c := &netCut{listen: ln.Addr().String(), target: net.JoinHostPort(host, targetPort), ln: ln}
	go c.accept(ln)
	return c, nil
}

// port is the relay's port: the port in the session's base URL.
func (c *netCut) port() string {
	_, p, _ := net.SplitHostPort(c.listen)
	return p
}

func (c *netCut) accept(ln net.Listener) {
	for {
		in, err := ln.Accept()
		if err != nil {
			return // the relay was cut
		}
		out, err := net.Dial("tcp", c.target)
		if err != nil {
			in.Close() // the server is down: the browser sees the connection close
			continue
		}
		if !c.track(in, out) {
			in.Close()
			out.Close()
			return
		}
		go c.relay(in, out)
		go c.relay(out, in)
	}
}

func (c *netCut) track(conns ...net.Conn) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ln == nil {
		return false
	}
	c.conns = append(c.conns, conns...)
	return true
}

func (c *netCut) relay(dst, src net.Conn) {
	_, _ = io.Copy(dst, src)
	dst.Close()
	src.Close()
	c.forget(src)
}

func (c *netCut) forget(conn net.Conn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, open := range c.conns {
		if open == conn {
			c.conns = append(c.conns[:i], c.conns[i+1:]...)
			return
		}
	}
}

// cut closes the relay and every connection through it. Cutting a cut relay does nothing.
func (c *netCut) cut() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ln == nil {
		return
	}
	c.ln.Close()
	c.ln = nil
	for _, conn := range c.conns {
		conn.Close()
	}
	c.conns = nil
}

// restore opens the relay again on the same address. Restoring an open relay does nothing.
func (c *netCut) restore() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ln != nil {
		return nil
	}
	ln, err := net.Listen("tcp", c.listen)
	if err != nil {
		return err
	}
	c.ln = ln
	go c.accept(ln)
	return nil
}
```

## Stage 2 — the server can stop and start again (`app.go`)

Apply exactly this change (the server start moves from `builtApp.start` to `RunningApp.launch`; the kill in `stop` to
`RunningApp.halt`; `stop` also cuts every relay):

```diff
--- /home/cesar/Dev/Project/webtyp/apptest/app.go	2026-12-07 13:08:53.999004758 -0300
+++ app.go	2026-12-09 19:32:48.342924181 -0300
@@ -105,8 +105,10 @@
 	dsn     string // the story's own temporary database URL
 	failDir string
 
-	server *exec.Cmd
+	build  *builtApp
+	server *exec.Cmd // nil while stopped (StopServer)
 	logs   *lockedBuffer
+	cuts   []*netCut // one per session: closed at stop
 	drop   func() error
 
 	lease        *devbrowser.HeadlessLease
@@ -121,7 +123,7 @@
 	if err != nil {
 		t.Fatalf("apptest: empty database: %v", err)
 	}
-	app := &RunningApp{t: t, dsn: testDSN, drop: drop, failDir: b.failDir, logs: &lockedBuffer{}}
+	app := &RunningApp{t: t, dsn: testDSN, drop: drop, failDir: b.failDir, logs: &lockedBuffer{}, build: b}
 
 	mig := exec.Command(b.migrate)
 	mig.Dir = b.root
@@ -133,18 +135,7 @@
 
 	port := freePort(t)
 	app.base, app.port = "https://"+loopbackHost+":"+port, port
-	app.server = exec.Command(b.server, argPort+port, argPublicDir+b.publicDir)
-	app.server.Dir = b.root
-	app.server.Env = append(os.Environ(), envDatabase+"="+testDSN, envSkipTruststore+"=1", envDevAutologin+"=", envDevNetwork+"=1")
-	app.server.Stdout, app.server.Stderr = app.logs, app.logs
-	if err := app.server.Start(); err != nil {
-		app.stop()
-		t.Fatalf("apptest: server start: %v", err)
-	}
-	if !app.waitHealthy() {
-		app.stop()
-		t.Fatalf("apptest: server not healthy after %s\n%s", startTimeout, app.logs.String())
-	}
+	app.launch()
 
 	lease, err := devbrowser.AcquireHeadless(context.Background())
 	if err != nil {
@@ -160,8 +151,8 @@
 // On a failed story it prints the server log.
 func (a *RunningApp) stop() {
 	a.sessMu.Lock()
-	stops := a.stopSessions
-	a.stopSessions = nil
+	stops, cuts := a.stopSessions, a.cuts
+	a.stopSessions, a.cuts = nil, nil
 	a.sessMu.Unlock()
 	for _, cancel := range stops {
 		cancel()
@@ -170,10 +161,10 @@
 		a.lease.Close()
 		a.lease = nil
 	}
-	if a.server != nil && a.server.Process != nil {
-		_ = a.server.Process.Kill()
-		_ = a.server.Wait()
+	for _, c := range cuts {
+		c.cut()
 	}
+	a.halt()
 	if a.t.Failed() {
 		a.t.Logf("server log:\n%s", a.logs.String())
 	}
@@ -184,6 +175,33 @@
 	}
 }
 
+// launch starts the server binary on the app's port and database and waits until it is healthy.
+func (a *RunningApp) launch() {
+	a.t.Helper()
+	b := a.build
+	a.server = exec.Command(b.server, argPort+a.port, argPublicDir+b.publicDir)
+	a.server.Dir = b.root
+	a.server.Env = append(os.Environ(), envDatabase+"="+a.dsn, envSkipTruststore+"=1", envDevAutologin+"=", envDevNetwork+"=1")
+	a.server.Stdout, a.server.Stderr = a.logs, a.logs
+	if err := a.server.Start(); err != nil {
+		a.stop()
+		a.t.Fatalf("apptest: server start: %v", err)
+	}
+	if !a.waitHealthy() {
+		a.stop()
+		a.t.Fatalf("apptest: server not healthy after %s\n%s", startTimeout, a.logs.String())
+	}
+}
+
+// halt kills the server process, if running.
+func (a *RunningApp) halt() {
+	if a.server != nil && a.server.Process != nil {
+		_ = a.server.Process.Kill()
+		_ = a.server.Wait()
+	}
+	a.server = nil
+}
+
 func (a *RunningApp) waitHealthy() bool {
 	deadline := time.Now().Add(startTimeout)
 	for time.Now().Before(deadline) {
```

## Stage 3 — every session goes through its own relay (`session.go`)

`session.go` may carry uncommitted lines of another wave when you start: keep them, apply only this change:

```diff
--- /home/cesar/Dev/Project/webtyp/apptest/session.go	2026-12-08 17:56:26.919874976 -0300
+++ session.go	2026-12-09 19:32:25.158842603 -0300
@@ -18,7 +18,8 @@
 type Session struct {
 	app    *RunningApp
 	ctx    context.Context
-	base   string // the app as this session's machine reaches it
+	base   string // the app as this session's machine reaches it: through its own relay (net)
+	net    *netCut
 	scope  string // CSS prefix of the screen on show after OpenScreen: the chassis keeps every screen mounted
 	errors []string
 }
@@ -26,7 +27,7 @@
 // NewSession opens a fresh browser context on this machine (loopback): nobody signed in.
 func (a *RunningApp) NewSession() *Session {
 	a.t.Helper()
-	return a.newSession(a.base)
+	return a.newSession(loopbackHost)
 }
 
 // NewSessionOnAnotherDevice opens a fresh browser context that reaches the app through this machine's network address,
@@ -37,16 +38,25 @@
 	if ip == "" {
 		a.t.Skip("apptest: this machine has no network address to act as a second device")
 	}
-	return a.newSession("https://" + ip + ":" + a.port)
+	return a.newSession(ip)
 }
 
-func (a *RunningApp) newSession(base string) *Session {
+// newSession opens a browser context whose machine reaches the app at host, through a relay the story can cut.
+func (a *RunningApp) newSession(host string) *Session {
 	a.t.Helper()
+	cut, err := newNetCut(host, a.port)
+	if err != nil {
+		a.t.Fatalf("apptest: network relay: %v", err)
+	}
+	a.sessMu.Lock()
+	a.cuts = append(a.cuts, cut)
+	a.sessMu.Unlock()
+	base := "https://" + host + ":" + cut.port()
 	ctx, cancel := chromedp.NewContext(a.browser, chromedp.WithNewBrowserContext())
 	a.sessMu.Lock()
 	a.stopSessions = append(a.stopSessions, cancel)
 	a.sessMu.Unlock()
-	s := &Session{app: a, ctx: ctx, base: base}
+	s := &Session{app: a, ctx: ctx, base: base, net: cut}
 	chromedp.ListenTarget(ctx, func(ev any) {
 		switch e := ev.(type) {
 		case *runtime.EventExceptionThrown:
```

## Stage 4 — the five steps (`network.go`, new)

```go
package apptest

// LoseNetwork cuts this session's machine off the network, as a pulled cable or a dropped Wi-Fi: every open
// connection drops and new ones are refused. The app's server and every other session keep running.
//
// Example: doctor.LoseNetwork().FillField("reason", "dolor abdominal")
func (s *Session) LoseNetwork() *Session {
	s.app.t.Helper()
	s.net.cut()
	return s
}

// RegainNetwork gives this session's machine its network back.
//
// Example: doctor.RegainNetwork().ExpectPageText("Todo sincronizado")
func (s *Session) RegainNetwork() *Session {
	s.app.t.Helper()
	if err := s.net.restore(); err != nil {
		s.fail("regain network", err.Error())
	}
	return s
}

// StopServer stops the app's server as a crash does (the process is killed); its database stays. Every session
// loses the server until StartServer.
//
// Example: app.StopServer()
func (a *RunningApp) StopServer() {
	a.t.Helper()
	a.halt()
}

// StartServer starts the same server binary again, on the same port and database, and waits until it answers.
//
// Example: app.StartServer()
func (a *RunningApp) StartServer() {
	a.t.Helper()
	a.launch()
}

// RestartServer stops and starts the server: what an update does.
//
// Example: app.RestartServer()
func (a *RunningApp) RestartServer() {
	a.t.Helper()
	a.halt()
	a.launch()
}
```

## Stage 5 — documentation

- `README.md` (≤ 150 lines): add a section `## Network and server steps` after the AI section, with this example and
  one sentence: each session reaches the app through its own relay, so cutting one person's network leaves the
  others connected.

```go
doctor := app.NewSession().OpenScreen("clinical_encounter")
doctor.LoseNetwork().FillField("reason", "dolor abdominal")   // this machine only
app.RestartServer()                                            // an update, for everyone
doctor.RegainNetwork().ExpectPageText("Todo sincronizado")
```

- `docs/TESTS.md`: create it if missing (header `| Test | Rule |`), one row per test of stage 1:
  `| [TestNetCut_CutDropsOpenConnectionsAndRefusesNewOnes](../netcut_test.go) | cutting drops open connections and refuses new ones |`,
  `| [TestNetCut_RestoreOpensTheSameAddressAgain](../netcut_test.go) | restoring reopens the same address and carries traffic |`,
  `| [TestNetCut_ServerDownClosesTheConnection](../netcut_test.go) | with the server down the relay accepts and then closes |`.

## Delivery check

1. `gotest` passes (it builds, vets, runs the tests with `-race`). A PR that does not compile, or whose tests could
   not run, is a failed delivery.
2. `grep -n "app.server = exec.Command" app.go` → exactly one line, inside `launch`.
3. `grep -rn "emulateNetworkConditions\|EmulateNetworkConditions" .` → empty.
4. `git diff --stat main` lists `netcut.go`, `netcut_test.go`, `network.go`, `app.go`, `session.go`, `README.md`,
   `docs/TESTS.md`, `docs/PLAN_OFFLINE.md`, and nothing else; `docs/PLAN.md` is unchanged.

Commit after every stage; never run `git reset`, `git restore`, `git checkout -- <file>` or `git stash`. Never write
a `go.sum` line by hand. Stuck for 30 minutes: open the PR anyway, listing what fails.

## Stages

| Stage | Files | Done when |
|---|---|---|
| 1 | `netcut_test.go`, `netcut.go` | the three `TestNetCut_*` pass |
| 2 | `app.go` | `gotest` builds |
| 3 | `session.go` | `gotest` builds |
| 4 | `network.go` | `gotest` passes |
| 5 | `README.md`, `docs/TESTS.md` | delivery check passes |
