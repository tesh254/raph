# Release signing recovery

The v0.11.0 `checksums.txt.minisig` identifies key `A898C689742F5B11` and does not verify with the updater's bundled key `F298E982E0BEE47F`. The v0.9.0 and v0.11.0 source trees contain the same trusted public key. GitHub artifact attestations for the published checksum and signature verify, but do not make the minisign signature valid for installed updaters. Do not skip updater signature verification or replace the trusted key to make this error disappear.

## Prepare

1. Securely locate the original private key corresponding to the public key already bundled in affected clients, and its password. A repository administrator should compare the public key derived from the secret with `internal/signing/raph.minisign.pub` in a trusted environment; never paste the private key or password into logs, issues, or chat. The differing signature key ID alone does not establish where the mismatch arose.
2. If the original private key is unavailable, stop. A newly generated key is not trusted by existing installations. Design and review a separate key-rotation and distribution plan; changing the embedded key in a future binary cannot repair old updaters.
3. Review this fix and the exact `main` commit planned for release. Update the repository signing secrets to the verified original key through the authorized secret-management process. Do not publish, rewrite, delete, or retag v0.11.0 as part of this preparation.

## Release and verify, after approval

1. Merge the reviewed fix with the appropriate release label, accounting for the automatic tag and release workflow. It must run from a commit containing the preflight. Do not release another commit that lacks it. The preflight signs and verifies a disposable probe with the configured secret before GoReleaser can publish anything.
2. Confirm the release run completes and inspect the new tag, checksum file, signature, artifact attestations, and Homebrew tap update. Verify the downloaded checksum signature with the public key in the v0.9.0 client; verify the archive checksum and GitHub attestations independently. Keep the existing v0.11.0 assets intact.
3. In a disposable environment, install a verified v0.9.0 release and run its unmodified `raph update` against the new latest stable release. Confirm its update succeeds and the installed binary reports the new version. Then verify OpenCode v2 setup and MCP connectivity in an isolated configuration.
4. Report the new version and checks, including any failures. A successful preflight verifies key compatibility; it does not prove every subsequent release or tap operation succeeded.

If publication fails after the tag is created, follow the general release recovery policy in `README.md`. Check the current release state before retrying: the workflow refuses to republish an existing release, and a published immutable release cannot be replaced.
