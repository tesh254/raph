# Changelog

## Unreleased

- Refuse release signatures that do not verify with the bundled updater key, and check the signing key before publishing release artifacts.

- Select release versions from `release:major`, `release:minor` or `release:patch` labels on merged pull requests instead of conventional commit messages. A merged pull request without exactly one release label fails the release workflow, and direct pushes to `main` no longer release automatically; the manual dispatch and manual tag push remain as recovery paths.
- Port the OpenCode workflow plugin to the v2 server API and preserve locally modified plugin files during setup. The plugin requires OpenCode v2; OpenCode v1 cannot load it. A plugin conflict is reported for that agent only; the other agents are still configured.
- Add a Herdr panel to browse and manage memories, handoffs, and synchronized repositories, and send saved context to an idle agent in the same space.
- Honor the shared `--format` resolution (explicit flag, `RAPH_FORMAT`/`RAPH_JSON`, or piped stdout) for `raph sync --status` JSON output; the default terminal output stays text.
- Write the OpenCode MCP entry in the v2 configuration shape (`mcp.servers.raph`) and pin its command to the installing binary's absolute path, so `raph update` — which replaces the binary in place — keeps OpenCode launching the current build. A v1-era entry placed directly under `mcp` is migrated away.
- Add `raph herdr setup` to install or update the Raph mod in the active Herdr layout while preserving other mods, with a dry run and conflict checks.

## Unreleased (target: v0.9.1)

The patch target is a deliberate exception for the MCP response changes below.

- Move the MCP server to Lebro and expose the existing tools through its adapter.
- Add `raph start --http-port 4546` for stateless Streamable HTTP on IPv4 loopback. The endpoint rejects browser Origin headers and untrusted Host headers, accepts request bodies up to 1 MiB, and is accessible to local processes without authentication.
- Keep stdio as the default transport and retain the existing local database.
- Return JSON text with structured tool results and generic handler errors. Clients that depend on formatted text or detailed errors need an update.
- Require Go 1.26 or later to build the CLI from source.
