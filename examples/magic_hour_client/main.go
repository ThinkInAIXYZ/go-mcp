// Command magic_hour_client connects to the remote Magic Hour MCP server over
// Streamable HTTP, lists its tools and calls one of them.
//
// Magic Hour generates and edits images, video and audio. The tool called here,
// get_account_info, only reads the account and does not spend credits.
//
// Usage:
//
//	MAGIC_HOUR_API_KEY=<your Magic Hour API key> go run ./examples/magic_hour_client
//
// See https://docs.magichour.ai/integration/model-context-protocol for how to get a key.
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
	apiKey := os.Getenv("MAGIC_HOUR_API_KEY")
	if apiKey == "" {
		log.Fatal("MAGIC_HOUR_API_KEY environment variable is not set")
	}

	t, err := transport.NewStreamableHTTPClientTransport(
		"https://mcp.magichour.ai/?profile=core",
		transport.WithStreamableHTTPClientOptionHeader(map[string]string{
			"Authorization": "Bearer " + apiKey,
		}),
	)
	if err != nil {
		log.Fatalf("Failed to create transport: %v", err)
	}

	cli, err := client.NewClient(t, client.WithClientInfo(&protocol.Implementation{
		Name:    "magic-hour-client-example",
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
		log.Printf("Failed to list tools: %v", err)
		return
	}
	for _, tool := range tools.Tools {
		log.Printf("- %s\n", tool.Name)
	}

	// Call Tool
	log.Println("Reading account info...")
	result, err := cli.CallTool(ctx, protocol.NewCallToolRequest("get_account_info", map[string]interface{}{}))
	if err != nil {
		log.Printf("Failed to call tool: %v", err)
		return
	}
	// The server lists its tools even when the key is wrong, so check the tool result.
	if result.IsError {
		log.Println("Magic Hour returned an error:")
	}
	for _, content := range result.Content {
		if text, ok := content.(*protocol.TextContent); ok {
			log.Println(text.Text)
		}
	}
}
