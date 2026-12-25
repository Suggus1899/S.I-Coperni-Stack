package httpx

import (
	"net"
	"net/http"
	"strings"
)

// ClientIP returns the client IP counting exactly trustProxy hops from the right of X-Forwarded-For.
// Counting from the right prevents clients from spoofing earlier X-Forwarded-For entries.
func ClientIP(r *http.Request, trustProxy int) string {
	remoteHost := stripPort(r.RemoteAddr)
	if trustProxy <= 0 {
		return remoteHost
	}
	xff := r.Header.Get("X-Forwarded-For")
	if xff == "" {
		return remoteHost
	}
	parts := strings.Split(xff, ",")
	var hops []string
	for _, p := range parts {
		ip := strings.TrimSpace(p)
		if net.ParseIP(ip) != nil {
			hops = append(hops, ip)
		}
	}
	if len(hops) == 0 {
		return remoteHost
	}
	// trustProxy trusted proxies appended right-to-left: client is at len(hops)-trustProxy.
	idx := len(hops) - trustProxy
	if idx < 0 {
		idx = 0
	}
	return hops[idx]
}

func stripPort(addr string) string {
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return addr
}
