package main

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"
)

// Name lookups for downloads. When NetMerge's own DNS is on, the PC's normal lookups are answered with made-up
// addresses (198.18.x.x) that only mean something inside the merge tunnel. Downloads leave through a chosen
// line without the tunnel, so such an address leads nowhere: the name is asked again out of that very line.

var (
	lookupIPs = func(ctx context.Context, host string) ([]net.IP, error) { return systemLookup(ctx, host) }
	dnsPort   = "53"

	resMu    sync.Mutex
	resCache = map[string]resEntry{}
)

type resEntry struct {
	ips []net.IP
	at  time.Time
}

func systemLookup(ctx context.Context, host string) ([]net.IP, error) {
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	var out []net.IP
	for _, a := range addrs {
		if a.IP.To4() != nil {
			out = append(out, a.IP.To4())
		}
	}
	if len(out) == 0 && err == nil {
		err = errors.New("no IPv4 address")
	}
	return out, err
}

// fakeIP: addresses of the benchmarking range 198.18.0.0/15, used by the merge engine's fake DNS answers.
func fakeIP(ip net.IP) bool {
	v := ip.To4()
	return v != nil && v[0] == 198 && (v[1] == 18 || v[1] == 19)
}

func realOnly(ips []net.IP) []net.IP {
	var out []net.IP
	for _, ip := range ips {
		if !fakeIP(ip) {
			out = append(out, ip)
		}
	}
	return out
}

// publicOnly drops home and provider network addresses (and link-local ones) from an answer.
func publicOnly(ips []net.IP) []net.IP {
	_, cgnat, _ := net.ParseCIDR("100.64.0.0/10")
	var out []net.IP
	for _, ip := range ips {
		if ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || cgnat.Contains(ip) {
			continue
		}
		out = append(out, ip)
	}
	return out
}

// resolveOn gives the IPv4 addresses of host as seen from the adapter a.
func resolveOn(ctx context.Context, a Adapter, host string) ([]net.IP, error) {
	key := a.Name + "|" + host
	resMu.Lock()
	if e, ok := resCache[key]; ok && time.Since(e.at) < 5*time.Minute {
		resMu.Unlock()
		return e.ips, nil
	}
	resMu.Unlock()
	store := func(ips []net.IP) ([]net.IP, error) {
		resMu.Lock()
		if len(resCache) > 2000 {
			resCache = map[string]resEntry{}
		}
		resCache[key] = resEntry{ips, time.Now()}
		resMu.Unlock()
		return ips, nil
	}
	sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	ips, err := lookupIPs(sctx, host)
	cancel()
	if err == nil && len(ips) > 0 {
		// Windows asks one line's DNS for every line. A router whose internet is down often answers every name
		// with its own local address (its "no internet" page); used for another line, that address would reach
		// that line's router instead (home routers share addresses) and make a working line look down. A local
		// answer from Windows is not used: the line's own DNS is asked instead.
		if real := publicOnly(realOnly(ips)); len(real) > 0 {
			return store(real)
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// ask out of the line itself: its router first, then two public servers
	var servers []string
	if a.Gateway != "" {
		servers = append(servers, a.Gateway)
	}
	servers = append(servers, "1.1.1.1", "8.8.8.8")
	lastErr := err
	for _, srv := range servers {
		srv := srv
		r := &net.Resolver{PreferGo: true, Dial: func(c context.Context, network, _ string) (net.Conn, error) {
			d := &net.Dialer{Timeout: 3 * time.Second, Control: bindControl(a.Index)}
			if ip := net.ParseIP(a.IP); ip != nil && ip.To4() != nil {
				if network == "tcp" || network == "tcp4" {
					d.LocalAddr = &net.TCPAddr{IP: ip}
				} else {
					d.LocalAddr = &net.UDPAddr{IP: ip}
				}
			}
			return d.DialContext(c, network, net.JoinHostPort(srv, dnsPort))
		}}
		qctx, qc := context.WithTimeout(ctx, 4*time.Second)
		addrs, e := r.LookupIP(qctx, "ip4", host)
		qc()
		if e != nil {
			lastErr = e
			continue
		}
		if real := realOnly(addrs); len(real) > 0 {
			return store(real)
		}
	}
	if lastErr == nil {
		lastErr = errors.New("the name could not be found")
	}
	return nil, lastErr
}

// dialOn opens a connection out of the adapter a, looking the name up through that adapter.
func dialOn(ctx context.Context, a Adapter, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	d := &net.Dialer{Timeout: 12 * time.Second, KeepAlive: 30 * time.Second, Control: bindControl(a.Index)}
	udp := network == "udp" || network == "udp4"
	// A target on this very computer never leaves through a line, and a socket tied to a
	// line's address cannot reach 127.x ("the requested address is not valid in its context").
	if tip := net.ParseIP(host); tip != nil && tip.IsLoopback() {
		if aip := net.ParseIP(a.IP); aip == nil || !aip.IsLoopback() {
			d.Control = nil
			if network == "tcp" {
				network = "tcp4"
			} else if network == "udp" {
				network = "udp4"
			}
			return d.DialContext(ctx, network, addr)
		}
	}
	if ip := net.ParseIP(a.IP); ip != nil && ip.To4() != nil {
		if udp {
			d.LocalAddr = &net.UDPAddr{IP: ip}
		} else {
			d.LocalAddr = &net.TCPAddr{IP: ip}
		}
	}
	if network == "tcp" {
		network = "tcp4"
	} else if network == "udp" {
		network = "udp4"
	}
	if net.ParseIP(host) != nil {
		return d.DialContext(ctx, network, addr)
	}
	ips, err := resolveOn(ctx, a, host)
	if err != nil {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	var last error
	for _, ip := range ips {
		c, e := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if e == nil {
			return c, nil
		}
		last = e
		if ctx.Err() != nil {
			break
		}
	}
	return nil, last
}
