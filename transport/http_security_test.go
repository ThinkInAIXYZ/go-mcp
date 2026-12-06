package transport

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Exercise the actual HTTP routers produced by all public constructors, with
// LocalAddrContextKey populated by net/http rather than by the test.
func securityTestTransport(t *testing.T, kind string, disable bool) (ServerTransport, http.Handler, string) {
	t.Helper()
	switch kind {
	case "http", "http stateful":
		mode := Stateless
		if kind == "http stateful" {
			mode = Stateful
		}
		tr := NewStreamableHTTPServerTransport("127.0.0.1:0",
			WithStreamableHTTPServerTransportOptionStateMode(mode),
			WithStreamableHTTPServerTransportOptionDisableLocalhostProtection(disable)).(*streamableHTTPServerTransport)
		t.Cleanup(tr.cancel)
		return tr, tr.httpSvr.Handler, "/mcp"
	case "http handler", "http stateful handler":
		mode := Stateless
		if kind == "http stateful handler" {
			mode = Stateful
		}
		tr, handler, err := NewStreamableHTTPServerTransportAndHandler(
			WithStreamableHTTPServerTransportAndHandlerOptionStateMode(mode),
			WithStreamableHTTPServerTransportAndHandlerOptionDisableLocalhostProtection(disable))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(tr.(*streamableHTTPServerTransport).cancel)
		return tr, handler.HandleMCP(), "/mcp"
	case "sse":
		tr, err := NewSSEServerTransport("127.0.0.1:0", WithSSEServerTransportOptionDisableLocalhostProtection(disable))
		if err != nil {
			t.Fatal(err)
		}
		concrete := tr.(*sseServerTransport)
		t.Cleanup(concrete.cancel)
		return tr, concrete.httpSvr.Handler, "/message?sessionID=test"
	case "sse handler":
		tr, handler, err := NewSSEServerTransportAndHandler("/message",
			WithSSEServerTransportAndHandlerOptionDisableLocalhostProtection(disable))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(tr.(*sseServerTransport).cancel)
		mux := http.NewServeMux()
		mux.Handle("/sse", handler.HandleSSE())
		mux.Handle("/message", handler.HandleMessage())
		return tr, mux, "/message?sessionID=test"
	default:
		t.Fatalf("unknown transport %q", kind)
		return nil, nil, ""
	}
}

func TestHTTPTransportRequestSecurity(t *testing.T) {
	for _, kind := range []string{"http", "http handler", "http stateful", "http stateful handler", "sse", "sse handler"} {
		t.Run(kind, func(t *testing.T) {
			for _, disable := range []bool{false, true} {
				name := "default"
				if disable {
					name = "host check disabled"
				}
				t.Run(name, func(t *testing.T) {
					tr, handler, endpoint := securityTestTransport(t, kind, disable)
					var calls int32
					tr.SetReceiver(ServerReceiverF(func(context.Context, string, []byte) (<-chan []byte, error) {
						atomic.AddInt32(&calls, 1)
						return nil, nil
					}))
					ts := httptest.NewServer(handler)
					defer ts.Close()
					hostStatus := http.StatusForbidden
					if disable {
						hostStatus = http.StatusAccepted
					}
					cases := []struct {
						name, host, origin, contentType string
						want                            int
					}{
						{"rebinding", "rebinding.attacker.example", "http://rebinding.attacker.example", "application/json", hostStatus},
						{"rebinding without Origin", "rebinding.attacker.example", "", "application/json", hostStatus},
						{"native client", "localhost", "", "application/json", http.StatusAccepted},
						{"IPv6 Host", "[::1]:8080", "", "application/json", http.StatusAccepted},
						{"JSON parameters", "127.0.0.1:8080", "", "application/json; charset=utf-8", http.StatusAccepted},
						{"Origin is opt in", "localhost", "https://browser.example", "application/json", http.StatusAccepted},
						{"missing content type", "localhost", "", "", http.StatusUnsupportedMediaType},
						{"plain text", "localhost", "https://attacker.example", "text/plain", http.StatusUnsupportedMediaType},
						{"form", "localhost", "", "application/x-www-form-urlencoded", http.StatusUnsupportedMediaType},
						{"JSON prefix", "localhost", "", "application/jsonp", http.StatusUnsupportedMediaType},
						{"invalid parameters", "localhost", "", "application/json; charset", http.StatusUnsupportedMediaType},
					}
					for _, tc := range cases {
						t.Run(tc.name, func(t *testing.T) {
							before := atomic.LoadInt32(&calls)
							req, err := http.NewRequest(http.MethodPost, ts.URL+endpoint,
								strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
							if err != nil {
								t.Fatal(err)
							}
							req.Host = tc.host
							req.Header.Set("Origin", tc.origin)
							req.Header.Set("Content-Type", tc.contentType)
							req.Header.Set("Accept", "application/json, text/event-stream")
							// Forwarded headers are not trusted to bypass the Host check.
							req.Header.Set("X-Forwarded-Host", "localhost")
							resp, err := ts.Client().Do(req)
							if err != nil {
								t.Fatal(err)
							}
							_, _ = io.Copy(io.Discard, resp.Body)
							_ = resp.Body.Close()
							if resp.StatusCode != tc.want {
								t.Fatalf("status = %d, want %d", resp.StatusCode, tc.want)
							}
							wantCalls := before
							if tc.want == http.StatusAccepted {
								wantCalls++
							}
							if got := atomic.LoadInt32(&calls); got != wantCalls {
								t.Fatalf("receiver calls = %d, want %d", got, wantCalls)
							}
						})
					}
					if disable {
						return
					}
					// Rebinding must also be stopped before opening or deleting sessions.
					for _, method := range []string{http.MethodGet, http.MethodDelete} {
						target := "/mcp"
						if strings.HasPrefix(kind, "sse") {
							target = "/sse"
						}
						req, err := http.NewRequest(method, ts.URL+target, nil)
						if err != nil {
							t.Fatal(err)
						}
						req.Host = "rebinding.attacker.example"
						resp, err := ts.Client().Do(req)
						if err != nil {
							t.Fatal(err)
						}
						_ = resp.Body.Close()
						if resp.StatusCode != http.StatusForbidden {
							t.Fatalf("%s returned %d", method, resp.StatusCode)
						}
					}
				})
			}
		})
	}
}

func TestHTTPRequestLocalAddressPolicy(t *testing.T) {
	cases := []struct {
		name, local, host string
		want              bool
	}{
		{"loopback IPv4", "127.0.0.1", "attacker.example", false},
		{"loopback subnet", "127.0.0.2", "attacker.example", false},
		{"loopback IPv6", "::1", "attacker.example", false},
		{"case insensitive localhost", "127.0.0.1", "LOCALHOST:8080", true},
		{"localhost suffix rejected", "127.0.0.1", "localhost.attacker.example", false},
		{"nonloopback deployment", "192.0.2.1", "mcp.example.com", true},
		{"missing local address", "", "mcp.example.com", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://localhost/mcp", nil)
			req.Host = tc.host
			if tc.local != "" {
				req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey,
					&net.TCPAddr{IP: net.ParseIP(tc.local), Port: 8080}))
			}
			w := httptest.NewRecorder()
			if got := validateHTTPRequest(w, req, false); got != tc.want {
				t.Fatalf("allowed = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHTTPProtectionOnWildcardListener(t *testing.T) {
	tr, handler, endpoint := securityTestTransport(t, "http", false)
	var calls int32
	tr.SetReceiver(ServerReceiverF(func(context.Context, string, []byte) (<-chan []byte, error) {
		atomic.AddInt32(&calls, 1)
		return nil, nil
	}))
	listener, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewUnstartedServer(handler)
	_ = ts.Listener.Close()
	ts.Listener = listener
	ts.Start()
	defer ts.Close()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, "http://127.0.0.1:"+port+endpoint,
		strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "rebinding.attacker.example"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden || atomic.LoadInt32(&calls) != 0 {
		t.Fatalf("status = %d, calls = %d", resp.StatusCode, atomic.LoadInt32(&calls))
	}
}
