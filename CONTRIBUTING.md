# Contributing

## Setup

```sh
go test ./...
go build ./cmd/raph
```

Use Go version from `go.mod`.

## Commit Style

Release automation on `main` reads commit messages to decide next semantic version.

- `BREAKING CHANGE` or `type!:` -> major
- `feat:` -> minor
- `fix:`, `perf:`, `refactor:` -> patch
- anything else -> patch fallback

Examples:

- `feat: add studio overview analytics`
- `fix: handle empty sqlite table rows`
- `refactor: simplify sync worker lifecycle`
- `feat!: change MCP response format`

## Pull Requests

- Branch from `main`
- Keep changes focused
- Run tests before opening PR
- Include manual verification notes for UI, sync, or release-flow changes
- Document user-facing command, MCP tool, schema, storage, or Studio behavior changes
- Call out destructive operations, migrations, background workers, and network calls in the PR description
- Update this file, `CHANGELOG.md`, the relevant local `docs/` pages, and the relevant pages in `tesh254/raph-docs` for each feature branch PR. Coordinate the CLI and docs PRs when the feature lives in another repository.

## Review Checklist

- `go test ./...` passes
- `go build ./cmd/raph` passes
- New MCP tools or arguments are documented in `README.md`
- Stateless HTTP MCP changes cover request cancellation, local Host and Origin checks, and tool behavior over both transports
- Database schema changes are backward compatible for existing `~/.raph/data/raph.db` files or include a migration path
- Background workers shut down cleanly and avoid duplicate long-running processes
- Networked features have bounded crawl/search limits and work without an embedding provider when possible
- Studio changes keep destructive actions explicit and local-only
- No real API keys, tokens, or local absolute paths are committed

## Release Flow

- Merges to `main` trigger `.github/workflows/version-tag.yml`
- Workflow computes next semantic version and pushes tag
- The same workflow then calls `.github/workflows/release.yml` so action-created tags still publish a release
- Manual tag pushes still trigger `.github/workflows/release.yml`
- GoReleaser publishes release artifacts and syncs cask metadata to `tesh254/homebrew-raph`
- `HOMEBREW_TAP_GITHUB_TOKEN` must have write access to both `tesh254/raph` and `tesh254/homebrew-raph`

## Changelog And Tags

Release tags follow semantic versioning in the form `vMAJOR.MINOR.PATCH`.

Tag bumps come from conventional commits since the previous release tag:

- `BREAKING CHANGE` in commit body, or `type!:` in subject -> major bump
- `feat:` -> minor bump
- `fix:`, `perf:`, or `refactor:` -> patch bump
- anything else -> patch bump

Examples:

- `feat(cli): add update progress output` -> `v0.2.0` if previous release was `v0.1.2`
- `fix(release): remove failing permission check` -> `v0.1.3`
- `refactor(core)!: change release archive layout` -> `v1.0.0`

Merge flow:

1. Merge to `main`
2. `version-tag` computes next tag from commit messages
3. `version-tag` pushes that tag
4. `version-tag` dispatches `release.yml`
5. `release.yml` publishes GitHub Release and updates `tesh254/homebrew-raph`

Manual release tag creation still works when needed:

```sh
git tag v0.1.0
git push origin v0.1.0
```

Manual tags still work:

```sh
git tag v0.1.0
git push origin v0.1.0
```

## Docs

- Update `README.md` when commands, release behavior, or install flow changes
- Update the separate `tesh254/raph-docs` repository when public usage docs or landing page content changes

## Agent integrations

The OpenCode v2 plugin embedded by `internal/agentsetup` and the repository copy under `.opencode/plugins` must stay in sync. Test setup upgrades and locally modified files with `go test ./internal/agentsetup`. Check the Herdr mod with `herdr-app check herdr/raph/mods/raph`; test in the app as well because the checker does not exercise asynchronous states.

Run `node --test herdr/raph/tests/model.test.mjs` for Herdr command construction. To exercise the panel commands against an isolated Raph database, build the CLI and set `RAPH_TEST_BIN` to the binary before running `node --experimental-vm-modules --test herdr/raph/tests/*.test.mjs`.

`raph herdr setup` embeds the Herdr mod from `herdr/raph/mods/raph`. Run `go test ./internal/herdrsetup` when changing layout placement or update behavior. Tests must keep unrelated layout nodes and local mod edits intact.
