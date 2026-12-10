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
