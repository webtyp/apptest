// Root-level test (justified): exercises unexported netCut relay directly — TCP cut/restore and dead-target behavior without launching a full browser and app binary.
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
