package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLineDiagDueOncePerHalfHourWhileOut(t *testing.T) {
	name := "diag-line"
	t0 := time.Date(2026, 12, 25, 19, 9, 55, 0, time.UTC)
	if lineDiagDue(name, false, false, t0) {
		t.Fatal("a working line gets no detail line")
	}
	if !lineDiagDue(name, true, true, t0) {
		t.Fatal("a line just left out gets a detail line")
	}
	if lineDiagDue(name, true, false, t0.Add(10*time.Second)) || lineDiagDue(name, true, false, t0.Add(29*time.Minute)) {
		t.Fatal("at most one detail line per half hour while out")
	}
	if !lineDiagDue(name, true, false, t0.Add(31*time.Minute)) {
		t.Fatal("a line still out after half an hour gets another detail line")
	}
	lineDiagDue(name, false, false, t0.Add(32*time.Minute)) // back: forgets
	if !lineDiagDue(name, true, true, t0.Add(33*time.Minute)) {
		t.Fatal("a line left out again gets a detail line at once")
	}
	lineDiagDue(name, false, false, t0)
}

func stepOf(t *testing.T, tr *http.Transport, url string) string {
	t.Helper()
	steps := &checkSteps{}
	c := &http.Client{Transport: tr, Timeout: 700 * time.Millisecond}
	req, _ := http.NewRequestWithContext(steps.with(context.Background()), "GET", url, nil)
	resp, err := c.Do(req)
	if err == nil {
		resp.Body.Close()
		t.Fatalf("%s: the check should fail", url)
	}
	return steps.name()
}

func TestCheckStepsSayWhereACheckStopped(t *testing.T) {
	// a server that takes the connection but never answers
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	if got := stepOf(t, &http.Transport{}, "http://"+ln.Addr().String()+"/generate_204"); got != "waiting for the answer" {
		t.Fatalf("silent server: %q", got)
	}

	// nothing listens: the connection itself fails (the probe URL's own "connect" must not matter)
	closed, _ := net.Listen("tcp4", "127.0.0.1:0")
	addr := closed.Addr().String()
	closed.Close()
	if got := stepOf(t, &http.Transport{}, "http://"+addr+"/connecttest.txt"); got != "connecting" {
		t.Fatalf("closed port: %q", got)
	}

	// the name is never found: a lookup asked over UDP out of the line does not count as connecting
	noName := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		d := &net.Dialer{}
		if c, err := d.DialContext(ctx, "udp4", "127.0.0.1:9"); err == nil {
			c.Close()
		}
		return nil, &net.DNSError{Err: "no such host", Name: "x", IsNotFound: true}
	}}
	if got := stepOf(t, noName, "http://connectivitycheck.example/generate_204"); got != "looking up the name" {
		t.Fatalf("lookup failure: %q", got)
	}
}

func TestRouterState(t *testing.T) {
	old := routerDial
	defer func() { routerDial = old }()
	a := Adapter{Name: "Wi-Fi 2", Index: 9, IP: "192.168.1.4", Gateway: "192.168.1.1"}
	cases := []struct {
		errs []error // per port tried
		want string
	}{
		{[]error{nil}, "its router answers"},
		{[]error{syscall.ECONNREFUSED}, "its router answers"},
		{[]error{errors.New("i/o timeout"), errors.New("connectex: No connection could be made because the target machine actively refused it.")}, "its router answers"},
		{[]error{errors.New("i/o timeout"), errors.New("i/o timeout")}, "its router does not answer (timeout)"},
		{[]error{errors.New("network is unreachable"), errors.New("network is unreachable")}, "its router cannot be reached (no route)"},
	}
	for i, c := range cases {
		n := 0
		routerDial = func(ctx context.Context, _ Adapter, addr string) (net.Conn, error) {
			if !strings.HasPrefix(addr, "192.168.1.1:") {
				t.Fatalf("dialled %s", addr)
			}
			err := c.errs[n]
			n++
			if err == nil {
				a, b := net.Pipe()
				b.Close()
				return a, nil
			}
			return nil, err
		}
		if got := routerState(a); !strings.HasPrefix(got, c.want) {
			t.Fatalf("case %d: %q, want %q", i, got, c.want)
		}
	}
	if got := routerState(Adapter{Name: "x"}); got != "its router is not known" {
		t.Fatalf("no gateway: %q", got)
	}
}

func TestLineDownDetailWritesNoAddress(t *testing.T) {
	read := withTempLog(t)
	old := routerDial
	defer func() { routerDial = old }()
	routerDial = func(context.Context, Adapter, string) (net.Conn, error) { return nil, errors.New("i/o timeout") }
	a := Adapter{Name: "Wi-Fi 2", Index: 9, IP: "192.168.1.4", Gateway: "192.168.1.1"}
	err := `Get "http://www.gstatic.com/generate_204": context deadline exceeded (Client.Timeout exceeded while awaiting headers)`
	lineDownDetail("Wi-Fi 2", a, "connecting", err, time.Date(2026, 12, 25, 19, 9, 39, 0, time.Local))
	log := read()
	if !strings.Contains(log, "connection Wi-Fi 2 out since 19:09: checks fail at connecting (timeout); its router does not answer (timeout)") {
		t.Fatalf("log: %q", log)
	}
	for _, bad := range []string{"192.168", "gstatic", "http"} {
		if strings.Contains(log, bad) {
			t.Fatalf("log names %q: %q", bad, log)
		}
	}
}
