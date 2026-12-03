# Changelog

## Unreleased (target: v0.9.1)

The patch target is a deliberate exception for the MCP response changes below.

- Move the MCP server to Lebro and expose the existing tools through its adapter.
- Add `raph start --http-port 4546` for stateless Streamable HTTP on IPv4 loopback. The endpoint rejects browser Origin headers and untrusted Host headers, accepts request bodies up to 1 MiB, and is accessible to local processes without authentication.
- Keep stdio as the default transport and retain the existing local database.
- Return JSON text with structured tool results and generic handler errors. Clients that depend on formatted text or detailed errors need an update.
- Require Go 1.26 or later to build the CLI from source.
