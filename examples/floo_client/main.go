// Command floo_client connects to the remote Floo MCP server over
// Streamable HTTP and lists its tools.
//
// Floo lets an agent build and run production web apps: hosting, Postgres,
// auth, scheduled jobs and storage, managed through MCP.
//
// Usage:
//
//	FLOO_KEY=<your Floo API key> go run ./examples/floo_client
//
// See https://getfloo.com/docs/guides/mcp for how to get a key.
package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/ThinkInAIXYZ/go-mcp/client"
	"github.com/ThinkInAIXYZ/go-mcp/protocol"
	"github.com/ThinkInAIXYZ/go-mcp/transport"
)

func main() {
	apiKey := os.Getenv("FLOO_KEY")
	if apiKey == "" {
		log.Fatal("FLOO_KEY environment variable is not set")
	}

	t, err := transport.NewStreamableHTTPClientTransport(
		"https://api.getfloo.com/mcp",
		transport.WithStreamableHTTPClientOptionHeader(map[string]string{
			"Authorization": "Bearer " + apiKey,
		}),
	)
	if err != nil {
		log.Fatalf("Failed to create transport: %v", err)
	}

	cli, err := client.NewClient(t, client.WithClientInfo(&protocol.Implementation{
		Name:    "floo-client-example",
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
