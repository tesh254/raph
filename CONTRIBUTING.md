# Contributing

## Setup

```sh
go test ./...
go build ./cmd/raph
```

Use Go version from `go.mod`.

## Commit Style

Use conventional commit messages. They keep the changelog readable, but release versions are selected by the release label on the merged pull request, not by commit messages.

- `feat:` for new behavior
- `fix:` for bug fixes
- `refactor:`, `perf:`, `docs:`, `test:`, `ci:`, `chore:` as appropriate
- `!` or a `BREAKING CHANGE` footer for breaking changes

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

- Merged pull requests to `main` trigger `.github/workflows/version-tag.yml`
- The merged pull request must have exactly one of `release:major`, `release:minor` or `release:patch`; the workflow fails when the label is missing or ambiguous
- The workflow computes the next semantic version from existing tags, tags the merge commit, and calls `.github/workflows/release.yml` in the same serialized run
- Direct pushes to `main` do not release; use the manual dispatch with an explicit bump or push a tag manually
- Manual tag pushes still trigger `.github/workflows/release.yml`
- GoReleaser publishes release artifacts and syncs cask metadata to `tesh254/homebrew-raph`
- Before publishing, the release workflow signs and verifies a disposable probe with the same bundled public key used by the updater; a mismatch must fail the job
- `HOMEBREW_TAP_GITHUB_TOKEN` must have write access to both `tesh254/raph` and `tesh254/homebrew-raph`

## Changelog And Tags

Release tags follow semantic versioning in the form `vMAJOR.MINOR.PATCH`. The next version comes from the release label on the merged pull request, not from commit messages:

- `release:major` -> major bump
- `release:minor` -> minor bump
- `release:patch` -> patch bump

Exactly one label is required. Missing or conflicting labels fail the workflow; fix the labels and re-run it. Conventional commit messages are still expected because GoReleaser filters changelog entries by type, but they no longer select the version.

Merge flow:

1. Merge the labeled pull request to `main`
2. `version-tag` selects the next tag from the label and existing tags
3. `version-tag` tags the merge commit
4. `version-tag` calls `release.yml`
5. `release.yml` publishes the GitHub Release and updates `tesh254/homebrew-raph`

Recovery:

- Labels cannot be changed after the fact by re-running the workflow: GitHub replays the original event payload. Use the manual dispatch with the intended bump instead; it tags the current `main` HEAD, so run it only when that commit should be released
- Re-run `version-tag` for a release that failed after tagging; a tag already pointing at the merge commit is reused
- Re-run `release.yml` with the tag when tagging succeeded but publishing failed
- Published immutable releases cannot be replaced; ship a patch release for a broken one

Manual tag creation still works when needed:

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
