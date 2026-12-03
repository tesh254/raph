# Raph for Herdr

The Raph mod adds a `□ Raph` button and panel for the active space. It runs Raph on the space's machine using the focused terminal's folder, so install Raph on each machine you use. The panel supports:

- Search and read project, shared, and global memories; create and edit them; and deprecate a memory after confirmation. Shared memory requires a scope ID.
- Search, read, create, edit, and permanently delete project or global handoffs. Deletion requires confirmation.
- Send a selected memory or handoff to an idle agent in the same space. The agent receives a request identifying the saved item; Herdr submits it as a new turn. No message is sent to a blocked or busy agent.
- View synchronized repositories and worker status, index the current folder without embeddings, or stop synchronizing a repository while keeping its indexed data.

Enter a search and press Enter or select Refresh. Memory edits preserve their stable key, scope, type, and existing tags; handoff edits preserve their identity. New items get unique keys so the same title does not replace an existing item. Content is passed as process arguments to the local CLI on the selected machine; avoid entering secrets. Editing and saving requires the active space and folder to remain unchanged. Indexing starts or reuses Raph's existing sync worker.

The panel uses CLI operations and does not yet expose every Raph feature: graph exploration, memory history, imports/exports, and agent setup remain available through Raph's CLI, MCP, and Studio. Handoffs support project and global scope; shared scope applies to memories.

## Install

Read your Herdr app's `AGENTS.md` first. Copy `mods/raph` to your Herdr app's `mods/raph` directory (normally `~/.config/herdr-app/mods/raph`). Preserve any existing mod of that name. Check the copy with `herdr-app check ~/.config/herdr-app/mods/raph`.

Add these nodes to a **copy** of your current layout, preserving all other nodes and settings. Put the button next to the tab bar and the panel alongside the work area:

```json
{ "id": "raph-toggle", "type": "block", "content": { "mod": "raph", "props": { "role": "toggle" } }, "size": { "px": 80 } }
```

```json
{ "id": "raph-panel", "type": "column", "children": [{ "id": "raph", "type": "block", "content": { "mod": "raph" } }], "size": { "px": 400 }, "min": 320, "max": 720 }
```

Switch to the copied layout. The button toggles the panel without changing spaces. To remove it, remove only these two nodes from your custom layout and remove the Raph mod directory after verifying it is the copy you installed. Herdr's built-in layouts are replaced on restart, so never edit them directly.
