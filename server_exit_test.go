package apptest

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// A server that refuses to start (a missing FILES_LOCATION, a bad database) closes at once: the story must fail then
// and say it closed, never wait the whole startTimeout for a server that is gone.
func TestRunningApp_SaysAtOnceThatTheServerClosed(t *testing.T) {
	app := &RunningApp{t: t, base: "https://" + loopbackHost + ":" + freePort(t), logs: &lockedBuffer{}}
	// This test binary with no test to run is a program that closes at once.
	if err := app.startServer(exec.Command(os.Args[0], "-test.run=^$")); err != nil {
		t.Fatal(err)
	}
	answer := make(chan error, 1)
	go func() { answer <- app.waitHealthy() }()
	select {
	case err := <-answer:
		if err == nil || !strings.Contains(err.Error(), "closed") {
			t.Fatalf("a server that closed answered %v, want an error that says it closed", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("still waiting for a server that closed")
	}
	app.halt()
}
