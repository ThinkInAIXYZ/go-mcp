# More Examples
References: https://github.com/ThinkInAIXYZ/mcp-servers

## Floo client

[`floo_client`](./floo_client) connects to the remote [Floo](https://getfloo.com/docs/guides/mcp) MCP server over Streamable HTTP and lists its tools. Floo lets an agent build and run production web apps: hosting, Postgres, auth, scheduled jobs and storage, managed through MCP.

```bash
FLOO_KEY=<your Floo API key> go run ./examples/floo_client
```
