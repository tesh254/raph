# Raph for Herdr

The Raph mod adds a `□ Raph` button and panel for the active space. It runs Raph on the space's machine using the focused terminal's folder, so install Raph on each machine you use. The panel supports:

- Search and read project, shared, and global memories; create and edit them; and deprecate a memory after confirmation. Shared memory requires a scope ID.
- Search, read, create, edit, and permanently delete project or global handoffs. Deletion requires confirmation.
- Send a selected memory or handoff to an idle agent in the same space. The agent receives a request identifying the saved item; Herdr submits it as a new turn. No message is sent to a blocked or busy agent.
- View synchronized repositories and worker status, index the current folder without embeddings, or stop synchronizing a repository while keeping its indexed data.

Enter a search and press Enter or select Refresh. Memory edits preserve their stable key, scope, type, and existing tags; handoff edits preserve their identity. New items get unique keys so the same title does not replace an existing item. Content is passed as process arguments to the local CLI on the selected machine; avoid entering secrets. Editing and saving requires the active space and folder to remain unchanged. Indexing starts or reuses Raph's existing sync worker.

The panel uses CLI operations and does not yet expose every Raph feature: graph exploration, memory history, imports/exports, and agent setup remain available through Raph's CLI, MCP, and Studio. Handoffs support project and global scope; shared scope applies to memories.

## Install or update

With the Raph version containing this mod installed, preview and then apply:

```sh
raph herdr setup --dry-run
raph herdr setup
```

The command adds the Raph button and panel to the current layout alongside existing mods. It updates only files owned by the Raph mod and leaves unrelated files and layout nodes in place. Running it again is safe. If a Raph file has local changes or a layout ID belongs to another component, the command stops and reports the conflict. Preserve your edits before resolving it.

Herdr's own layouts are replaced on startup. When one is active, the command uses Herdr to clone it and switches to the copy before adding Raph. Herdr must be running for that case. A custom layout stays selected. The command needs a supported tab bar and work-area row; if it cannot find them, it leaves the layout alone and reports the problem. `HERDR_APP_HOME` selects an alternative Herdr home.

To remove the mod manually, remove only the `raph-toggle` and `raph-panel` nodes from your custom layout and remove `mods/raph` after verifying it is the Raph installation. Never edit Herdr's built-in layouts directly.
