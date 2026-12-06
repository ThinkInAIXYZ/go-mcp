package transport

import (
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// validateHTTPRequest follows the official Go SDK's HTTP transport policy:
// protect loopback connections from DNS rebinding and require JSON POST bodies.
// Origin checks are left to optional application middleware.
func validateHTTPRequest(w http.ResponseWriter, r *http.Request, disableLocalhostProtection bool) bool {
	if !disableLocalhostProtection {
		localAddr, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
		if ok && localAddr != nil && isLoopbackAddress(localAddr.String()) && !isLoopbackAddress(r.Host) {
			http.Error(w, "Forbidden: invalid Host header", http.StatusForbidden)
			return false
		}
	}
	if r.Method == http.MethodPost {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			http.Error(w, "Content-Type must be 'application/json'", http.StatusUnsupportedMediaType)
			return false
		}
	}
	return true
}

func isLoopbackAddress(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = strings.Trim(address, "[]")
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}
