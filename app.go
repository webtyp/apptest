package apptest

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"webtyp.com/devbrowser"
	"webtyp.com/env"
	"webtyp.com/lang"
	"webtyp.com/postgres"
	"webtyp.com/sitec"
)

// What the generated mains read (appkitc templates): web/server/main.go and migrate/main.go.
const (
	envDatabase       = "DATABASE_URL"
	envSkipTruststore = "WEBTYP_LOCALCERT_SKIP_TRUSTSTORE" // httpd.EnvSkipTruststore: never prompt for sudo in a test
	envDevAutologin   = "DEV_AUTOLOGIN"                    // auth.EnvDevAutologin: emptied, a story signs in like a person
	envDevNetwork     = "WEBTYP_DEV_NETWORK"               // httpd.EnvDevNetwork: "1", NewSessionOnAnotherDevice enters by the network IP
	argPort           = "-server_port="
	argPublicDir      = "-server_public_dir="
	serverEntry       = "./web/server"
	devTag            = "dev"
	healthPath        = "/health"
	databasePrefix    = "apptest_"
	loopbackHost      = "127.0.0.1" // never "localhost": it may resolve to ::1, a device the app never registered
	startTimeout      = 90 * time.Second
	stepTimeout       = 10 * time.Second
)

// migrateEntries are where an app keeps its migration main (project-layout): the first that exists is used.
var migrateEntries = []string{"./migrate", "./cmd/migrate"}

// builtApp is the app compiled once per Run: its server and migration binaries, and its site.
type builtApp struct {
	root, dsn          string
	server, migrate    string
	publicDir, failDir string
}

func buildApp(t *testing.T, appRoot string) *builtApp {
	t.Helper()
	return buildAppWithTags(t, appRoot, devTag)
}

func buildAppProd(t *testing.T, appRoot string) *builtApp {
	t.Helper()
	return buildAppWithTags(t, appRoot, "")
}

func buildAppWithTags(t *testing.T, appRoot, buildTags string) *builtApp {
	t.Helper()
	root, err := filepath.Abs(appRoot)
	if err != nil {
		t.Fatalf("apptest: app root %s: %v", appRoot, err)
	}
	dsn, ok := env.LookupAt(envDatabase, filepath.Join(root, ".env"))
	if !ok || dsn == "" {
		t.Fatalf("apptest: no %s for %s — type it in the SECRETS tab of webtyp", envDatabase, root)
	}
	tmp := t.TempDir()
	b := &builtApp{root: root, dsn: dsn, server: filepath.Join(tmp, "server"), migrate: filepath.Join(tmp, "migrate"),
		publicDir: filepath.Join(tmp, "public"), failDir: filepath.Join(os.TempDir(), "apptest-failures")}

	mode := sitec.ModeRelease
	if buildTags != "" {
		goBuild(t, root, "-tags", buildTags, "-o", b.server, serverEntry)
		mode = sitec.ModeDev
	} else {
		goBuild(t, root, "-o", b.server, serverEntry)
	}
	entry := ""
	for _, e := range migrateEntries {
		if _, err := os.Stat(filepath.Join(root, e)); err == nil {
			entry = e
			break
		}
	}
	if entry == "" {
		t.Fatalf("apptest: %s has no migration main (%s)", root, strings.Join(migrateEntries, " or "))
	}
	goBuild(t, root, "-o", b.migrate, entry)

	out, err := sitec.BuildWithConfig(sitec.BuildConfig{RootDir: root, Mode: mode, OutputDir: b.publicDir})
	if err != nil {
		t.Fatalf("apptest: site build: %v", err)
	}
	if len(out.LargeFiles()) > 0 {
		t.Fatalf("apptest: the site declares large files; apptest does not place them yet")
	}
	if err := out.WriteTo(sitec.NewOsFS()); err != nil {
		t.Fatalf("apptest: site write: %v", err)
	}
	loadSiteTranslations(t, b.publicDir)
	return b
}

// loadSiteTranslations loads the compiled lang.<hash>.json bundle (when sitec emitted one)
// into webtyp/lang so lang.Translate calls inside stories match the language the browser renders.
func loadSiteTranslations(t testing.TB, publicDir string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(publicDir, "lang.*.json"))
	if err != nil {
		t.Fatalf("apptest: glob translations: %v", err)
	}
	if len(matches) == 0 {
		matches, err = filepath.Glob(filepath.Join(publicDir, "lang.json"))
		if err != nil {
			t.Fatalf("apptest: glob translations: %v", err)
		}
	}
	if len(matches) == 0 {
		return
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("apptest: read translations %s: %v", matches[0], err)
	}
	if err := lang.Load(data); err != nil {
		t.Fatalf("apptest: load translations %s: %v", matches[0], err)
	}
	lang.OutLang()
}

func goBuild(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("go", append([]string{"build"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("apptest: go build %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// RunningApp is the app up for one story: its own empty database (migrated), its own server and its own browser.
type RunningApp struct {
	t       *testing.T
	base    string // https://127.0.0.1:<port>
	port    string
	dsn     string // the story's own temporary database URL
	failDir string

	build  *builtApp
	server *exec.Cmd     // nil while stopped (StopServer)
	exited chan struct{} // closed when the server process ends, by itself or by halt
	logs   *lockedBuffer
	cuts   []*netCut // one per session: closed at stop
	drop   func() error

	lease        *devbrowser.HeadlessLease
	browser      context.Context // shared headless Chrome allocator context
	sessMu       sync.Mutex
	stopSessions []context.CancelFunc
}

func (b *builtApp) start(t *testing.T) *RunningApp {
	t.Helper()
	return b.startWithEnv(t)
}

func (b *builtApp) startWithEnv(t *testing.T, extraEnv ...string) *RunningApp {
	t.Helper()
	testDSN, drop, err := postgres.NewEmptyDatabase(b.dsn, databasePrefix)
	if err != nil {
		t.Fatalf("apptest: empty database: %v", err)
	}
	app := &RunningApp{t: t, dsn: testDSN, drop: drop, failDir: b.failDir, logs: &lockedBuffer{}, build: b}

	mig := exec.Command(b.migrate)
	mig.Dir = b.root
	mig.Env = append(os.Environ(), envDatabase+"="+testDSN)
	if out, err := mig.CombinedOutput(); err != nil {
		app.stop()
		t.Fatalf("apptest: migration: %v\n%s", err, out)
	}

	port := freePort(t)
	app.base, app.port = "https://"+loopbackHost+":"+port, port
	app.launchWithEnv(extraEnv...)

	lease, err := devbrowser.AcquireHeadless(context.Background())
	if err != nil {
		app.stop()
		t.Fatalf("apptest: Chrome: %v", err)
	}
	app.lease = lease
	app.browser = lease.Context()
	return app
}

// stop closes every session context, releases the shared Chrome lease, stops the server and drops the database.
// On a failed story it prints the server log.
func (a *RunningApp) stop() {
	a.sessMu.Lock()
	stops, cuts := a.stopSessions, a.cuts
	a.stopSessions, a.cuts = nil, nil
	a.sessMu.Unlock()
	for _, cancel := range stops {
		cancel()
	}
	if a.lease != nil {
		a.lease.Close()
		a.lease = nil
	}
	for _, c := range cuts {
		c.cut()
	}
	a.halt()
	if a.t.Failed() {
		a.t.Logf("server log:\n%s", a.logs.String())
	}
	if a.drop != nil {
		if err := a.drop(); err != nil {
			a.t.Errorf("apptest: drop database: %v", err)
		}
	}
}

// launch starts the server binary on the app's port and database and waits until it is healthy.
func (a *RunningApp) launch() {
	a.t.Helper()
	a.launchWithEnv()
}

// launchWithEnv starts the server binary with extra environment variables and waits until it is healthy.
func (a *RunningApp) launchWithEnv(extraEnv ...string) {
	a.t.Helper()
	b := a.build
	server := exec.Command(b.server, argPort+a.port, argPublicDir+b.publicDir)
	server.Dir = b.root
	envVars := append(os.Environ(), envDatabase+"="+a.dsn, envSkipTruststore+"=1", envDevAutologin+"=", envDevNetwork+"=1")
	server.Env = append(envVars, extraEnv...)
	server.Stdout, server.Stderr = a.logs, a.logs
	if err := a.startServer(server); err != nil {
		a.stop()
		a.t.Fatalf("apptest: server start: %v", err)
	}
	if err := a.waitHealthy(); err != nil {
		a.stop()
		a.t.Fatalf("%v\n%s", err, a.logs.String())
	}
}

// startServer starts the server process and watches for its end: exec.Cmd only knows a process ended after Wait.
func (a *RunningApp) startServer(server *exec.Cmd) error {
	if err := server.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	a.server, a.exited = server, exited
	go func() {
		_ = server.Wait()
		close(exited)
	}()
	return nil
}

// halt kills the server process, if running.
func (a *RunningApp) halt() {
	if a.server != nil {
		_ = a.server.Process.Kill()
		<-a.exited
	}
	a.server = nil
}

// waitHealthy waits until the server answers its health path; the error says whether it closed or never answered.
func (a *RunningApp) waitHealthy() error {
	deadline := time.Now().Add(startTimeout)
	for time.Now().Before(deadline) {
		if resp, err := insecureClient.Get(a.base + healthPath); err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-a.exited:
			return fmt.Errorf("apptest: the server closed before it answered %s (%s)", healthPath, a.server.ProcessState)
		case <-time.After(200 * time.Millisecond):
		}
	}
	return fmt.Errorf("apptest: server not healthy after %s", startTimeout)
}

// networkAddress is the first non-loopback IPv4 address of this machine, "" when it has none. The app sees a browser
// that reaches it through this address as a different device from loopback (every loopback address is one machine to
// the app: input.CanonicalIP).
func networkAddress() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, addr := range addrs {
		if n, ok := addr.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
			return n.IP.String()
		}
	}
	return ""
}

// insecureClient asks the app's health route over its local certificate, which no test machine trusts. It is used
// only to know the server is up: every step of a story goes through the browser.
var insecureClient = &http.Client{Timeout: stepTimeout, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", loopbackHost+":0")
	if err != nil {
		t.Fatalf("apptest: free port: %v", err)
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

// lockedBuffer collects the server output written from its process pipes while the story reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// DatabaseURL returns the connection string of this story's own temporary database. Use it ONLY for scenarios whose
// real product entry point is a database import (never to shortcut a step a person does on screen).
func (a *RunningApp) DatabaseURL() string {
	return a.dsn
}

// Fatalf fails the story with a message about the app (a prior step the app refused, for instance).
func (a *RunningApp) Fatalf(format string, args ...any) {
	a.t.Helper()
	a.t.Fatalf(format, args...)
}

// Logf writes to the story's log (shown on failure or with -v).
func (a *RunningApp) Logf(format string, args ...any) {
	a.t.Helper()
	a.t.Logf(format, args...)
}
