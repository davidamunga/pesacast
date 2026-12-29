package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/davidamunga/pesacast/server/internal/auth"
)

// visitors finds where a request really comes from. A proxy in front hides that and passes it on in
// X-Forwarded-For, which anyone else could fill with anything.
type visitors struct {
	proxies []netip.Prefix
	log     *slog.Logger
	warn    sync.Once
}

// address returns a key for the visitor's network. sure is false if many people could share the key
// because a proxy did not say, or is not one we were told to trust.
func (v *visitors) address(r *http.Request) (key string, sure bool) {
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return "unknown", false
	}
	ip := remote.Addr().Unmap().WithZone("")
	passedOn := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if passedOn != "" && !v.isProxy(ip) {
		v.warn.Do(func() {
			v.log.Warn("requests come through a proxy that is not in PESACAST_TRUSTED_PROXIES, so visitors cannot be told apart")
		})
		return network(ip), false
	}
	// Each proxy adds the address it saw at the end, so the last one that is not a proxy is the visitor.
	for _, hop := range slices.Backward(strings.Split(passedOn, ",")) {
		if !v.isProxy(ip) {
			break
		}
		next, err := netip.ParseAddr(strings.TrimSpace(hop))
		if err != nil {
			break
		}
		ip = next.Unmap().WithZone("")
	}
	return network(ip), !v.isProxy(ip)
}

func (v *visitors) isProxy(ip netip.Addr) bool {
	return slices.ContainsFunc(v.proxies, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// network groups IPv6 by /64, because one home or phone has all of those addresses.
func network(ip netip.Addr) string {
	if ip.Is6() {
		p, _ := ip.Prefix(64)
		return p.String()
	}
	return ip.String()
}

// refusals turns away an address that keeps being refused, before it costs a look in the database.
// The phone app keeps a payment that gets 429. Requests that are accepted never count, and nobody is
// turned away unless we are sure of the address: otherwise one stranger could hold up every phone.
func refusals(v *visitors, limit *auth.Limit, now func() time.Time, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, sure := v.address(r)
		if !sure {
			next.ServeHTTP(w, r)
			return
		}
		if wait := limit.Wait(key, now()); wait > 0 {
			retryAfter(w, wait)
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusTooManyRequests)
			io.WriteString(w, "Too many wrong tries from this network. Trying again later.\n")
			return
		}
		rec := &recorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.status >= 400 && rec.status < 500 {
			limit.Take(key, now())
		}
	})
}
