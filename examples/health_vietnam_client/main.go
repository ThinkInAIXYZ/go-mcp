// Command health_vietnam_client connects to the public, zero-auth Health Vietnam
// MCP server over Streamable HTTP and lists its tools.
//
// Health Vietnam exposes 12 read-only tools covering evidence-based medical
// guides, 41 clinical/WHO Asia-Pacific calculators, medical directories, and
// healthcare career references across 8 web languages.
//
// Usage:
//
//	go run ./examples/health_vietnam_client
//
// See https://healthvietnam.com/ai-agent for endpoint documentation and
// https://github.com/healthvietnam/healthvietnam.com for the open repository.
//
// Note: All outputs are informational only and must not be used for medical
// diagnosis or treatment; do not send personal health information (PHI) or PII.
package main

import (
	"context"
	"log"
	"time"

	"github.com/ThinkInAIXYZ/go-mcp/client"
	"github.com/ThinkInAIXYZ/go-mcp/protocol"
	"github.com/ThinkInAIXYZ/go-mcp/transport"
)

func main() {
	// An explicit User-Agent header avoids default Go-http-client filtering on
	// the public Cloudflare edge while requiring no API key or OAuth token.
	t, err := transport.NewStreamableHTTPClientTransport(
		"https://healthvietnam.com/mcp",
		transport.WithStreamableHTTPClientOptionHeader(map[string]string{
			"User-Agent": "go-mcp-health-vietnam-example/1.0",
		}),
	)
	if err != nil {
		log.Fatalf("Failed to create transport: %v", err)
	}

	cli, err := client.NewClient(t, client.WithClientInfo(&protocol.Implementation{
		Name:    "health-vietnam-client-example",
		Version: "1.0.0",
	}))
	if err != nil {
		log.Fatalf("Failed to new client: %v", err)
	}
	defer func() {
		if err = cli.Close(); err != nil {
			log.Fatalf("Failed to close client: %v", err)
		}
	}()

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// List Tools
	log.Println("Listing available tools...")
	tools, err := cli.ListTools(ctx)
	if err != nil {
		log.Fatalf("Failed to list tools: %v", err)
	}
	for _, tool := range tools.Tools {
		log.Printf("- %s: %s\n", tool.Name, tool.Description)
	}
}
