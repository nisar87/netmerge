package main

import (
	"context"
	"net"
	"net/http/httptrace"
	"strconv"
	"strings"
	"sync"
	"time"
)

// When a line is left out because its checks fail, the log so far only said "timeout": it could not tell a line
// that cannot reach its own router (weak Wi-Fi, a stuck adapter) from a router whose internet is down. When a line
// is left out, and every half hour while it stays out, one line says at which step the checks fail and whether the
// line's router answers. No address or website name is written.

const lineDiagGap = 30 * time.Minute

var (
	lineDiagMu   sync.Mutex
	lineDiagLast = map[string]time.Time{} // per line: when its last detail line was written
)

// lineDiagDue tells whether a detail line about this line may be written now: when it has just been left out, and
// then at most once per lineDiagGap while it stays out. A line that is back forgets its time.
func lineDiagDue(name string, dead, justLeftOut bool, now time.Time) bool {
	lineDiagMu.Lock()
	defer lineDiagMu.Unlock()
	if !dead {
		delete(lineDiagLast, name)
		return false
	}
	if last, ok := lineDiagLast[name]; ok && !justLeftOut && now.Sub(last) < lineDiagGap {
		return false
	}
	lineDiagLast[name] = now
	return true
}

// checkSteps follows one check through its steps (httptrace), so a failed check says where it stopped: a
// timeout while connecting and one while waiting for the answer give the same error text.
type checkSteps struct {
	mu   sync.Mutex
	step int // 0 looking up the name, 1 connecting, 2 waiting for the answer
}

func (c *checkSteps) reach(n int) {
	c.mu.Lock()
	if n > c.step {
		c.step = n
	}
	c.mu.Unlock()
}

// with gives ctx carrying a trace that moves the steps along.
func (c *checkSteps) with(ctx context.Context) context.Context {
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		// the line's own name lookups (resolveOn) dial UDP with this same context: only a TCP connection counts
		ConnectStart: func(network, _ string) {
			if strings.HasPrefix(network, "tcp") {
				c.reach(1)
			}
		},
		GotConn: func(httptrace.GotConnInfo) { c.reach(2) },
	})
}

func (c *checkSteps) name() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return [...]string{"looking up the name", "connecting", "waiting for the answer"}[c.step]
}

// routerDial opens a connection to the router out of the line (replaced in tests).
var routerDial = func(ctx context.Context, a Adapter, addr string) (net.Conn, error) {
	d := &net.Dialer{Control: bindControl(a.Index)}
	if ip := net.ParseIP(a.IP); ip != nil && ip.To4() != nil {
		d.LocalAddr = &net.TCPAddr{IP: ip}
	}
	return d.DialContext(ctx, "tcp4", addr)
}

// routerState says whether the line's router answers: a connection accepted or refused both show it is there.
func routerState(a Adapter) string {
	if net.ParseIP(a.Gateway) == nil {
		return "its router is not known"
	}
	last := ""
	for _, port := range []string{"53", "80"} {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		start := time.Now()
		c, err := routerDial(ctx, a, net.JoinHostPort(a.Gateway, port))
		cancel()
		ms := time.Since(start).Milliseconds()
		if err == nil {
			c.Close()
			return "its router answers (" + strconv.FormatInt(ms, 10) + " ms)"
		}
		cls := failClass(err.Error())
		if cls == "refused" || cls == "reset" {
			return "its router answers (" + strconv.FormatInt(ms, 10) + " ms)"
		}
		last = cls
	}
	if last == "unreachable" {
		return "its router cannot be reached (no route)"
	}
	return "its router does not answer (" + last + ")"
}

// lineDownDetail writes the detail line for a line that is left out.
func lineDownDetail(name string, a Adapter, step, lastErr string, since time.Time) {
	how := "left out"
	if !since.IsZero() {
		how = "out since " + since.Format("15:04")
	}
	logf("connection %s %s: checks fail at %s (%s); %s", name, how, step, failClass(lastErr), routerState(a))
}
