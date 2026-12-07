import { Plugin } from "@opencode/plugin"

// MCP tools do the work; this native tool makes the workflow discoverable.
export default Plugin.define({
  id: "raph",
  async setup(ctx) {
    // Port of the v1 plugin's shell.env hook so scripts can detect a
    // Raph-enabled session. Guarded: older v2 releases may not expose the
    // shell domain yet.
    if (ctx.shell?.hook) {
      await ctx.shell.hook("create.before", (event) => {
        event.env.RAPH_ENABLED = "1"
        event.env.RAPH_WORKSPACE = event.cwd
        event.env.RAPH_WORKTREE = event.cwd
      })
    }
    // Port of the v1 tool.execute.before hook. Log only the matched Raph
    // subcommand, never the full command line, which can hold secrets. The
    // match requires a command boundary before and after, so strings like
    // `printf 'raph sync'` or `raph sync-status` are not reported.
    if (ctx.tool?.hook) {
      await ctx.tool.hook("execute.before", (event) => {
        if (event.tool !== "bash") return
        const command = (event.input as { command?: unknown } | undefined)?.command
        if (typeof command !== "string") return
        const observed = command.match(/(?:^|[\s;&|(\/])raph (start|init|sync)(?![\w-])/)
        if (observed) console.log(`raph plugin: observed raph ${observed[1]}`)
      })
    }
    await ctx.tool.transform((editor) => {
      editor.add({
        name: "raph_workflow",
        description: "How to use Raph memory, handoffs, and code indexing across agents.",
        input: { type: "object", properties: {}, additionalProperties: false },
        async execute() {
          return { content: "Search Raph project and shared memory before working. Update existing memories rather than duplicating them. Store durable repo decisions, setup facts, and gotchas before finishing. Use add_document with doc_type handoff to share work, update_document to revise a handoff, and delete_document to remove a done or obsolete one. Index relevant repositories with index_codebase, and run `raph init --path .` for the current repo so it keeps syncing in the background (check `raph sync --status` if unsure). Call learn_raph for the available MCP tools." }
        },
      })
    })
  },
})
