package transport

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ThinkInAIXYZ/go-mcp/pkg"
)

func TestSSE(t *testing.T) {
	var (
		err    error
		svr    ServerTransport
		client ClientTransport
	)

	// Get an available port
	port, err := getAvailablePort()
	if err != nil {
		t.Fatalf("Failed to get available port: %v", err)
	}

	serverAddr := fmt.Sprintf("127.0.0.1:%d", port)
	serverURL := fmt.Sprintf("http://%s/sse", serverAddr)

	if svr, err = NewSSEServerTransport(serverAddr); err != nil {
		t.Fatalf("NewSSEServerTransport failed: %v", err)
	}

	if client, err = NewSSEClientTransport(serverURL); err != nil {
		t.Fatalf("NewSSEClientTransport failed: %v", err)
	}

	testTransport(t, client, svr)
}

func TestSSEHandler(t *testing.T) {
	var (
		messageURL = "/message"
		port       int

		err    error
		svr    ServerTransport
		client ClientTransport
	)

	// Get an available port
	port, err = getAvailablePort()
	if err != nil {
		t.Fatalf("Failed to get available port: %v", err)
	}

	serverAddr := fmt.Sprintf("http://127.0.0.1:%d", port)
	serverURL := fmt.Sprintf("%s/sse", serverAddr)

	svr, handler, err := NewSSEServerTransportAndHandler(fmt.Sprintf("%s%s", serverAddr, messageURL))
	if err != nil {
		t.Fatalf("NewSSEServerTransport failed: %v", err)
	}

	// 设置 HTTP 路由
	http.Handle("/sse", handler.HandleSSE())
	http.Handle(messageURL, handler.HandleMessage())

	errCh := make(chan error, 1)
	go func() {
		if e := http.ListenAndServe(fmt.Sprintf(":%d", port), nil); e != nil {
			log.Fatalf("Failed to start HTTP server: %v", e)
		}
	}()

	// Use select to handle potential errors
	select {
	case err = <-errCh:
		t.Fatalf("http.ListenAndServe() failed: %v", err)
	case <-time.After(time.Second):
		// Server started normally
	}

	if client, err = NewSSEClientTransport(serverURL); err != nil {
		t.Fatalf("NewSSEClientTransport failed: %v", err)
	}

	testTransport(t, client, svr)
}

// getAvailablePort returns a port that is available for use
func getAvailablePort() (int, error) {
	addr, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("failed to get available port: %v", err)
	}
	defer func() {
		if err = addr.Close(); err != nil {
			fmt.Println(err)
		}
	}()

	port := addr.Addr().(*net.TCPAddr).Port
	return port, nil
}

func Test_joinPath(t *testing.T) {
	type args struct {
		u    *url.URL
		elem []string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "1",
			args: args{
				u: func() *url.URL {
					uri, err := url.Parse("https://google.com/api/v1")
					if err != nil {
						panic(err)
					}
					return uri
				}(),
				elem: []string{"/test"},
			},
			want: "https://google.com/api/v1/test",
		},
		{
			name: "2",
			args: args{
				u: func() *url.URL {
					uri, err := url.Parse("/api/v1")
					if err != nil {
						panic(err)
					}
					return uri
				}(),
				elem: []string{"/test"},
			},
			want: "/api/v1/test",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			joinPath(tt.args.u, tt.args.elem...)
			if got := tt.args.u.String(); got != tt.want {
				t.Errorf("joinPath() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_sseClientTransport_handleSSEEvent(t1 *testing.T) {
	type fields struct {
		serverURL *url.URL
		logger    pkg.Logger
	}
	type args struct {
		event string
		data  string
	}
	tests := []struct {
		name   string
		fields fields
		args   args
		want   string
	}{
		{
			name: "1",
			fields: fields{
				serverURL: func() *url.URL {
					uri, err := url.Parse("https://api.baidu.com/mcp")
					if err != nil {
						panic(err)
					}
					return uri
				}(),
				logger: pkg.DefaultLogger,
			},
			args: args{
				event: "endpoint",
				data:  "/sse/messages",
			},
			want: "https://api.baidu.com/sse/messages",
		},
		{
			name: "2",
			fields: fields{
				serverURL: func() *url.URL {
					uri, err := url.Parse("https://api.baidu.com/mcp")
					if err != nil {
						panic(err)
					}
					return uri
				}(),
				logger: pkg.DefaultLogger,
			},
			args: args{
				event: "endpoint",
				data:  "https://api.google.com/sse/messages",
			},
			want: "https://api.google.com/sse/messages",
		},
	}
	for _, tt := range tests {
		t1.Run(tt.name, func(t1 *testing.T) {
			t := &sseClientTransport{
				serverURL:    tt.fields.serverURL,
				logger:       tt.fields.logger,
				endpointChan: make(chan struct{}),
			}
			t.handleSSEEvent(tt.args.event, tt.args.data)
			if t.messageEndpoint.String() != tt.want {
				t1.Errorf("handleSSEEvent() = %v, want %v", t.messageEndpoint.String(), tt.want)
			}
		})
	}
}

func TestSSEHandler_endpointEscapesCopiedParams(t *testing.T) {
	const userID = "a+b&user_id=admin c%"

	svr, handler, err := NewSSEServerTransportAndHandler("/message",
		WithSSEServerTransportAndHandlerOptionCopyParamKeys([]string{"user_id"}))
	if err != nil {
		t.Fatalf("NewSSEServerTransportAndHandler failed: %v", err)
	}
	svr.SetSessionManager(newMockSessionManager())

	httpSvr := httptest.NewServer(handler.HandleSSE())
	defer httpSvr.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, httpSvr.URL+"?user_id="+url.QueryEscape(userID), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var data string
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		if line := scanner.Text(); strings.HasPrefix(line, "data: ") {
			data = strings.TrimPrefix(line, "data: ")
			break
		}
	}
	if data == "" {
		t.Fatalf("no endpoint event received: %v", scanner.Err())
	}

	endpoint, err := url.Parse(data)
	if err != nil {
		t.Fatalf("endpoint %q is not a valid URL: %v", data, err)
	}
	query := endpoint.Query()
	if got := query["user_id"]; !reflect.DeepEqual(got, []string{userID}) {
		t.Errorf("endpoint %q: user_id = %q, want %q", data, got, []string{userID})
	}
	if query.Get("sessionID") == "" {
		t.Errorf("endpoint %q has no sessionID", data)
	}
}
