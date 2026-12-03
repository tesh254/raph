# Raph for Herdr

The Raph mod adds a `□ Raph` button and a panel for the active space. It reads project or global memory and handoffs and lists synchronized repositories by running `raph` on the space's machine. Select an item to read it. Enter a search and select Refresh to filter memories or handoffs. Install Raph on every machine on which you use the panel.

This initial panel is read-only. Memory and handoff creation, editing, cross-agent sharing, shared-scope browsing, and repository management remain available through Raph's MCP tools and CLI; they are not yet implemented in the panel.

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
