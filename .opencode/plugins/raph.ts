import { Plugin } from "@opencode/plugin"

// MCP tools do the work; this native tool makes the workflow discoverable.
export default Plugin.define({
  id: "raph",
  async setup(ctx) {
    await ctx.tool.transform((editor) => {
      editor.add({
        name: "raph_workflow",
        description: "How to use Raph memory, handoffs, and code indexing across agents.",
        input: { type: "object", properties: {}, additionalProperties: false },
        async execute() {
          return { content: "Search Raph project and shared memory before working. Update existing memories rather than duplicating them. Store durable repo decisions, setup facts, and gotchas before finishing. Use add_document with doc_type handoff to share work, update_document to revise a handoff, and delete_document to remove a done or obsolete one. Index relevant repositories with index_codebase. Call learn_raph for the available MCP tools." }
        },
      })
    })
  },
})
