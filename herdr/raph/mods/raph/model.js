// Pure command construction. Herdr executes argv directly, without a shell.
export function listArgs(tab, scope, scopeID, cwd, query) {
  if (tab === "Repositories") return ["--quiet", "--format", "json", "sync", "--status"];
  const args = tab === "Memory"
    ? ["--quiet", "--format", "json", "mem", "search", "--scope", scope, "--path", cwd, "--query", query, "--limit", "100"]
    : ["--quiet", "--format", "json", "doc", "list", "--type", "handoff", "--scope", scope, "--path", cwd, "--query", query, "--limit", "100"];
  if (tab === "Memory" && scope === "shared") args.push("--scope-id", required(scopeID, "Shared scope"));
  return args;
}
function required(value, name) {
  if (!String(value ?? "").trim()) throw new Error(`${name} is required.`);
  return String(value).trim();
}
export function saveArgs({ tab, scope, scopeID, cwd, title, content, item, key }) {
  title = required(title, "Title");
  if (!String(content ?? "").trim()) throw new Error("Content is required.");
  content = String(content);
  if (content.length > 32000) throw new Error("Content must be 32,000 characters or less.");
  if (tab === "Memory") {
    const args = ["--quiet", "--format", "json", "mem", "set", "--scope", scope, "--path", cwd,
      "--title", title, "--type", item?.knowledge_type ?? "decision", "--key", item?.memory_key ?? required(key, "Key")];
    if (item?.scope_id) args.push("--scope-id", item.scope_id);
    else if (scope === "shared") args.push("--scope-id", required(scopeID, "Shared scope"));
    for (const tag of item?.display_tags ?? []) {
      const csv = /[",\r\n]/.test(tag) ? `"${tag.replace(/"/g, '""')}"` : tag;
      args.push("--tag", csv);
    }
    return [...args, "--", content];
  }
  if (tab === "Handoffs") {
    if (content === "-") throw new Error("Content '-' is read as stdin by the CLI; use different content or add a character.");
    if (item) return ["--quiet", "--format", "json", "doc", "update", "--title", title, "--", item.id, content];
    return ["--quiet", "--format", "json", "doc", "add", "--type", "handoff", "--scope", scope, "--path", cwd, "--title", title, "--key", required(key, "Key"), "--no-embeddings", "--", content];
  }
  throw new Error("Select memory or handoffs first.");
}
export function deleteArgs(tab, item) {
  const id = required(tab === "Memory" ? item?.node?.id : item?.id, "Item ID");
  return tab === "Memory" ? ["--quiet", "mem", "rm", "--", id] : ["--quiet", "doc", "rm", "--", id];
}
export function sharePrompt(tab, item) {
  if (tab === "Handoffs") return `Read the Raph handoff with ID ${required(item?.id, "Handoff ID")} and use it as context for this work.`;
  if (tab === "Memory") return `Use Raph to find memory with node ID ${required(item?.node?.id, "Memory ID")} (scope: ${required(item?.scope_type, "Scope")}, scope ID: ${required(item.scope_id, "Scope ID")}, key: ${required(item?.memory_key, "Memory key")}) and use it as context for this work.`;
  throw new Error("Select a memory or handoff first.");
}
