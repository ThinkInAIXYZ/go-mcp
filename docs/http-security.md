# HTTP transport security

The SSE and Streamable HTTP server transports follow the official Go SDK's
HTTP request policy. The policy is applied by both the standalone constructors
and the `AndHandler` constructors, before reading request bodies, creating
sessions, or dispatching messages.

## Default behavior

- If the connection arrives on a loopback local address, the request's `Host`
  must be `localhost` (case-insensitive) or a loopback IP address, optionally
  with a port. Other hosts receive HTTP 403.
- This uses `http.LocalAddrContextKey`, populated by Go's HTTP server, rather
  than the configured listen address or the remote client's address. It also
  protects connections to `127.0.0.1` when listening on `0.0.0.0`.
- POST requests must have media type `application/json`. Parameters such as
  `charset=utf-8` are accepted. Missing, malformed, or other content types
  receive HTTP 415. This prevents browsers from using a simple `text/plain`
  or form POST to dispatch MCP messages without a CORS preflight.
- Non-loopback connections are not restricted to local hostnames. If the local
  address context is absent (for example, with a custom HTTP adapter), the
  automatic Host check does not run. Such adapters must preserve the local
  address context or enforce Host validation themselves.
- Origin validation is opt-in through application middleware. An absent Origin
  does not bypass the default Host or Content-Type checks. An Origin on a
  JSON request is not automatically rejected by the transport.

The Host policy is for DNS rebinding protection. It does not authenticate a
client and is not a substitute for authentication and authorization. The SDK
strategy does not, by itself, implement the MCP specification's separate
requirement to validate present Origin headers. Applications that need that
validation should install suitable Origin-validation middleware on all MCP
endpoints.

## Migration and reverse proxies

The provided Go HTTP clients already send `Content-Type: application/json`.
Custom clients must send it too; adding an `Accept` header alone is insufficient.

A reverse proxy forwarding a public Host to a loopback backend will now get
HTTP 403. Configure a trusted proxy to validate the public Host and forward a
loopback Host to the backend, or explicitly disable the backend's automatic
Host check after enforcing an equivalent check at the proxy/middleware layer.
The backend does not trust `Forwarded` or `X-Forwarded-Host` to bypass protection.
Only trust those headers when a trusted proxy strips untrusted client values.

For example, for an application behind such a proxy:

```go
tr := transport.NewStreamableHTTPServerTransport("127.0.0.1:8080",
    transport.WithStreamableHTTPServerTransportOptionDisableLocalhostProtection(true),
)
```

The four corresponding options are:

- `WithStreamableHTTPServerTransportOptionDisableLocalhostProtection`
- `WithStreamableHTTPServerTransportAndHandlerOptionDisableLocalhostProtection`
- `WithSSEServerTransportOptionDisableLocalhostProtection`
- `WithSSEServerTransportAndHandlerOptionDisableLocalhostProtection`

Pass `true` to disable only the automatic Host check. JSON Content-Type
validation remains enabled. Do not disable the Host check merely to silence a
403 on an unprotected local service.

## Optional cross-origin protection

The library continues to support Go 1.18. Applications using Go 1.25 or later
can wrap the embedded handlers with the standard library's
`http.CrossOriginProtection`, following the official Go SDK's middleware
recommendation:

```go
tr, handler, err := transport.NewStreamableHTTPServerTransportAndHandler()
if err != nil {
    return err
}
// Register tr with server.NewServer and register the application's tools.
_ = tr
protection := http.NewCrossOriginProtection()
if err := protection.AddTrustedOrigin("https://app.example.com"); err != nil {
    return err
}
mux := http.NewServeMux()
mux.Handle("/mcp", protection.Handler(handler.HandleMCP()))
```

For SSE, wrap both `handler.HandleSSE()` and `handler.HandleMessage()`. On older
Go versions, use an application middleware implementing the required Origin
policy. Browser-based clients and extensions may need explicit trusted origins.

`http.CrossOriginProtection` implements browser cross-origin request protection;
its safe-method and Fetch Metadata behavior is not a strict Origin allowlist
for every request. If strict MCP Origin validation is required, use middleware
that checks each present Origin, including GET requests, and returns HTTP 403
for invalid origins. CORS response headers alone are not a Host allowlist or
authentication mechanism.

## Reference

The implementation policy was checked against official Go SDK commit
[`e3114cbc`](https://github.com/modelcontextprotocol/go-sdk/tree/e3114cbc2913c08cb153f360e5c4d1b1aa29f35d),
particularly `mcp/streamable.go`, `mcp/sse.go`, and `internal/util/net.go`.
