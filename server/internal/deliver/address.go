package deliver

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

// A webhook goes wherever an owner says, so it must not become a way to reach what only this server
// can reach. The address is checked when connecting, not only when it is saved: a name can point
// somewhere else later.

var errNotAllowed = errors.New("this address may not be used")

func ranges(all ...string) (out []netip.Prefix) {
	for _, r := range all {
		out = append(out, netip.MustParsePrefix(r))
	}
	return out
}

var (
	// Cloud providers answer with a server's own credentials at these. Never allowed.
	never = ranges("0.0.0.0/32", "169.254.0.0/16", "100.100.100.200/32", "192.0.0.192/32", "168.63.129.16/32", "224.0.0.0/4", "240.0.0.0/4",
		"::/128", "fe80::/10", "fd00:ec2::/32", "fd20:ce::254/128", "ff00::/8")
	// This computer and networks that are not the internet. OrbStack uses 0.250.250.254 for the
	// computer that Docker runs on. The last ones carry an IPv4 address inside.
	private = ranges("0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "172.16.0.0/12", "192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15",
		"::1/128", "fc00::/7", "::/96", "64:ff9b::/96", "64:ff9b:1::/48", "2001::/32", "2002::/16")
)

func within(ip netip.Addr, all []netip.Prefix) bool {
	for _, p := range all {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// may says whether to connect. Without HTTPS only a private address will do, where nobody on the
// internet can read along.
func may(ip netip.Addr, allowPrivate, plain bool) bool {
	ip = ip.Unmap().WithZone("")
	if !ip.IsValid() || within(ip, never) {
		return false
	}
	if within(ip, private) {
		return allowPrivate
	}
	return !plain
}

// CheckURL refuses what could never work. Where a name points is found out when connecting.
func CheckURL(address string, allowPrivate bool) error {
	u, err := url.Parse(address)
	if err != nil || len(address) > 2000 || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return errNotAllowed
	}
	plain := u.Scheme == "http"
	if u.Scheme != "https" && !(plain && allowPrivate) {
		return errNotAllowed
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !may(ip, allowPrivate, plain) {
		return errNotAllowed
	}
	return nil
}

// Dialer connects only to addresses that may be used, and checks that after looking up the name. With
// plain, what is sent can be read on the way, so it goes only to private addresses.
func Dialer(allowPrivate, plain bool) *net.Dialer {
	return &net.Dialer{
		Timeout: tryWithin,
		ControlContext: func(_ context.Context, _, address string, _ syscall.RawConn) error {
			to, err := netip.ParseAddrPort(address)
			if err != nil || !may(to.Addr(), allowPrivate, plain) {
				return errNotAllowed
			}
			return nil
		},
	}
}

// Client is for requests to an address that someone typed. Check it with CheckURL first.
func Client(allowPrivate, plain bool) *http.Client {
	return &http.Client{
		Timeout: tryWithin,
		// No Proxy: it would connect for us, and skip the check above.
		Transport: &http.Transport{DialContext: Dialer(allowPrivate, plain).DialContext, ForceAttemptHTTP2: true, MaxIdleConnsPerHost: 1, IdleConnTimeout: time.Minute, MaxResponseHeaderBytes: 64 << 10},
		// A payment must not end up somewhere the owner did not enter.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
