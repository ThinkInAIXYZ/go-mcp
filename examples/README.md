# More Examples
References: https://github.com/ThinkInAIXYZ/mcp-servers

## Floo client

[`floo_client`](./floo_client) connects to the remote [Floo](https://getfloo.com/docs/guides/mcp) MCP server over Streamable HTTP and lists its tools. Floo lets an agent build and run production web apps: hosting, Postgres, auth, scheduled jobs and storage, managed through MCP.

```bash
FLOO_KEY=<your Floo API key> go run ./examples/floo_client
```

## Magic Hour client

[`magic_hour_client`](./magic_hour_client) connects to the remote [Magic Hour](https://docs.magichour.ai/integration/model-context-protocol) MCP server over Streamable HTTP, lists its tools and calls `get_account_info`, which does not spend credits. [Magic Hour](https://magichour.ai) generates and edits images, video and audio.

```bash
MAGIC_HOUR_API_KEY=<your Magic Hour API key> go run ./examples/magic_hour_client
```
