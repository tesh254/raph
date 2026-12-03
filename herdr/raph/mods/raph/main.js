import { View, div } from "gpui-kit";
import { h_flex, v_flex, Input, InputState, Textarea, TextareaState } from "gpui-base";
import { agents, exec, focused, hc, layout, props, run, spaces, theme } from "herdr";
import { deleteArgs, listArgs, saveArgs, sharePrompt } from "./model.js";

const PANEL = "raph-panel";
const stop = (_event, cx) => cx.stop_propagation();
function find(node, id) {
  if (node?.id === id) return node;
  for (const child of node?.children ?? []) { const found = find(child, id); if (found) return found; }
  return null;
}
function button(id, label, click, selected = false) {
  const t = theme();
  return div().id(id).px(8).py(5).rounded(5).text_color(selected ? t.foreground : t.muted)
    .bg(selected ? t.selected : t.chrome).hover(s => s.bg(t.hover)).cursor_pointer()
    .on_mouse_down("left", stop).on_click(click).child(label);
}
function field(state, t) {
  return div().px(8).py(5).rounded(5).border_1().border_color(t.border).bg(t.background)
    .child(Input.new(state).w_full().text_size(12).text_color(t.foreground));
}

export default class Raph extends View {
  init(_props, cx) {
    this.tab = "Memory"; this.scope = "project";
    this.query = InputState.new({ placeholder: "Search" });
    this.scopeID = InputState.new({ placeholder: "Shared scope ID" });
    this.title = InputState.new({ placeholder: "Title" });
    this.content = TextareaState.new({ placeholder: "Write the memory or handoff", rows: 8 });
    this.query.on("submit", (_e, cx) => this.load(cx));
    this.scopeID.on("submit", (_e, cx) => this.load(cx));
    this.scopeID.on("change", (_e, cx) => {
      ++this.serial; this.items = []; this.detail = null;
      this.result = "Press Enter or Refresh to load this scope."; cx.notify();
    });
    this.result = "Loading…"; this.items = []; this.detail = null;
    this.contextKey = ""; this.serial = 0; this.busy = false; this.mode = "list";
    cx.timer.every(2000, cx => {
      if (props()?.role === "toggle" || find(layout(), PANEL)?.hidden || this.busy) return;
      const context = this.context();
      if (context && context.key !== this.contextKey && !["edit", "confirm", "share"].includes(this.mode)) this.load(cx);
    });
  }
  context() {
    const space = spaces().find(s => s.active);
    if (!space) return null;
    const f = focused();
    const cwd = (f?.space === space.id && f?.cwd) || space.folder;
    if (!cwd) return null;
    return { cwd, on: space.machine ?? null, space: space.id, key: `${space.machine ?? "local"}:${space.id}:${cwd}` };
  }
  load(cx) {
    const context = this.context();
    if (!context) { this.result = "Open a space with a working folder."; cx.notify(); return; }
    this.contextKey = context.key;
    const tab = this.tab, serial = ++this.serial;
    this.result = "Loading…"; this.items = []; this.detail = null; this.mode = "list"; cx.notify();
    let args;
    try { args = listArgs(tab, this.scope, this.scopeID.value(), context.cwd, this.query.value()); }
    catch (error) { this.result = String(error.message ?? error); cx.notify(); return; }
    cx.spawn(async cx => {
      try {
        const res = await exec("raph", args, { cwd: context.cwd, on: context.on, timeout: 30000 });
        if (serial !== this.serial || this.context()?.key !== context.key) return;
        if (res.code !== 0) this.result = res.stderr.trim() || `Raph exited with code ${res.code}.`;
        else {
          const data = JSON.parse(res.stdout);
          if (tab === "Repositories") {
            this.items = data.repositories ?? [];
            this.result = data.running ? "Background sync is running." : "Background sync is stopped.";
          } else {
            this.items = tab === "Memory" ? (data.matches ?? []) : (data ?? []);
            this.result = this.items.length ? "Select an item to read it." : "Nothing found.";
          }
        }
      } catch (error) {
        if (serial !== this.serial || this.context()?.key !== context.key) return;
        this.result = `Could not load Raph: ${String(error.message ?? error)}`;
      }
      cx.notify();
    });
  }
  edit(item, cx) {
    this.detail = item;
    const node = this.tab === "Memory" ? item?.node : item;
    this.title.set_value(node?.name ?? ""); this.content.set_value(node?.content ?? "");
    this.actionKey = this.context()?.key; this.error = ""; this.mode = "edit"; cx.notify();
  }
  runCommand(args, cx, timeout = 30000) {
    const context = this.context();
    if (!context || context.key !== this.actionKey) { this.error = "The active space or folder changed. Cancel and try again."; cx.notify(); return; }
    if (this.busy) return;
    this.busy = true; this.error = "Working…"; cx.notify();
    cx.spawn(async cx => {
      try {
        const res = await exec("raph", args, { cwd: context.cwd, on: context.on, timeout });
        if (res.code !== 0) throw new Error(res.stderr.trim() || `Raph exited with code ${res.code}.`);
        this.busy = false; this.error = "";
        if (this.context()?.key !== context.key) { this.contextKey = ""; cx.notify(); return; }
        this.load(cx);
      } catch (error) { this.busy = false; this.error = String(error.message ?? error); cx.notify(); }
    });
  }
  save(cx) {
    try {
      const ctx = this.context();
      const key = `herdr/${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
      const args = saveArgs({ tab: this.tab, scope: this.scope, scopeID: this.scopeID.value(), cwd: ctx?.cwd,
        title: this.title.value(), content: this.content.value(), item: this.detail, key });
      this.runCommand(args, cx);
    } catch (error) { this.error = String(error.message ?? error); cx.notify(); }
  }
  share(agent, cx) {
    const context = this.context();
    const live = agents().find(a => a.address === agent.address && a.space === context?.space);
    if (!context || context.key !== this.actionKey || !live || live.status === "blocked") {
      this.error = "The space or agent changed, or the agent is waiting for input. Nothing was sent."; cx.notify(); return;
    }
    if (this.busy) return;
    this.busy = true; this.error = "Sending…"; cx.notify();
    cx.spawn(async cx => {
      try {
        const message = sharePrompt(this.tab, this.detail);
        const result = await hc(["send", "--if", "idle", live.address, message]);
        if (result.code !== 0) throw new Error(result.stderr.trim() || "The agent did not accept the handoff.");
        this.busy = false; this.mode = "detail"; this.error = `Sent to ${live.program?.name ?? live.address}.`; cx.notify();
      } catch (error) { this.busy = false; this.error = String(error.message ?? error); cx.notify(); }
    });
  }
  render() {
    const t = theme();
    if (props()?.role === "toggle") return h_flex().size_full().items_center().bg(t.chrome)
      .child(button("raph-toggle", "□ Raph", () => run("layout.toggle", { id: PANEL }), !find(layout(), PANEL)?.hidden));
    const ctx = this.context(), node = this.tab === "Memory" ? this.detail?.node : this.detail;
    const panel = v_flex().gap(8);
    if (this.mode === "edit") {
      panel.child(div().font_semibold().child(`${this.detail ? "Edit" : "New"} ${this.tab === "Memory" ? "memory" : "handoff"}`))
        .child(field(this.title, t)).child(div().h(160).px(8).py(5).rounded(5).border_1().border_color(t.border).bg(t.background)
          .child(Textarea.new(this.content).size_full().text_size(12).text_color(t.foreground)))
        .child(h_flex().gap(4).child(button("raph-save", this.busy ? "Saving…" : "Save", (_e, cx) => this.save(cx)))
          .child(button("raph-cancel", "Cancel", (_e, cx) => { if (!this.busy) { this.mode = this.detail ? "detail" : "list"; this.error = ""; cx.notify(); } })));
    } else if (this.mode === "confirm") {
      panel.child(div().font_semibold().child(this.tab === "Memory" ? "Deprecate this memory?" : this.tab === "Handoffs" ? "Permanently delete this handoff?" : "Stop syncing this repository?"))
        .child(div().text_color(t.muted).child(this.tab === "Repositories" ? "Indexed data will be kept." : node?.name ?? ""))
        .child(h_flex().gap(4).child(button("raph-confirm", this.busy ? "Working…" : "Confirm", (_e, cx) => {
          try { const args = this.tab === "Repositories" ? ["--quiet", "sync", "--remove", "--keep-data", "--path", this.detail.path] : deleteArgs(this.tab, this.detail); this.runCommand(args, cx, 600000); }
          catch (error) { this.error = String(error.message ?? error); cx.notify(); }
        })).child(button("raph-cancel-confirm", "Cancel", (_e, cx) => { if (!this.busy) { this.mode = "detail"; this.error = ""; cx.notify(); } })));
    } else if (this.mode === "share") {
      const available = agents().filter(a => a.space === ctx?.space);
      panel.child(div().font_semibold().child("Send to an agent in this space"))
        .child(div().text_color(t.muted).child("The agent will receive a request to read this item; its current draft is preserved."))
        .when(!available.length, el => el.child(div().child("No running agents in this space.")))
        .children(available.map((a, i) => button(`raph-agent-${i}`, `${a.program?.name ?? a.address} · ${a.status}`, (_e, cx) => this.share(a, cx))))
        .child(button("raph-cancel-share", "Cancel", (_e, cx) => { if (!this.busy) { this.mode = "detail"; this.error = ""; cx.notify(); } }));
    } else if (this.mode === "detail") {
      panel.child(button("raph-back", "← Back", (_e, cx) => this.load(cx)))
        .child(div().font_semibold().child(this.tab === "Repositories" ? this.detail.path : node?.name ?? "Untitled"))
        .when(this.tab !== "Repositories", el => el.child(div().child(node?.content ?? "")))
        .child(h_flex().gap(4)
          .when(this.tab !== "Repositories", el => el.child(button("raph-edit", "Edit", (_e, cx) => this.edit(this.detail, cx)))
            .child(button("raph-share", "Send to agent", (_e, cx) => { this.actionKey = ctx?.key; this.mode = "share"; this.error = ""; cx.notify(); })))
          .child(button("raph-delete", this.tab === "Memory" ? "Deprecate" : this.tab === "Handoffs" ? "Delete" : "Stop sync", (_e, cx) => { this.actionKey = ctx?.key; this.mode = "confirm"; this.error = ""; cx.notify(); })));
    } else {
      panel.child(div().text_color(t.muted).child(this.result))
        .children(this.items.map((item, i) => button(`raph-item-${i}`, this.tab === "Repositories" ? item.path : (this.tab === "Memory" ? item.node?.name : item.name) || "Untitled", (_e, cx) => { this.detail = item; this.actionKey = ctx?.key; this.mode = "detail"; this.error = ""; cx.notify(); })));
    }
    if (this.error) panel.child(div().text_color(t.blocked).child(this.error));
    return v_flex().size_full().bg(t.chrome).text_color(t.foreground).p(12).gap(10)
      .child(h_flex().items_center().child(div().font_semibold().text_size(15).child("□ Raph"))
        .child(div().flex_1()).child(button("raph-refresh", "Refresh", (_e, cx) => { if (!this.busy && !["edit", "confirm", "share"].includes(this.mode)) this.load(cx); })))
      .child(h_flex().gap(4).children(["Memory", "Handoffs", "Repositories"].map(tab =>
        button(`raph-${tab}`, tab, (_e, cx) => { if (!this.busy) { this.tab = tab; if (tab !== "Memory" && this.scope === "shared") this.scope = "project"; this.load(cx); } }, this.tab === tab))))
      .when(this.mode === "list" && this.tab !== "Repositories", el => el.child(h_flex().gap(4).items_center()
        .children((this.tab === "Memory" ? ["project", "shared", "global"] : ["project", "global"]).map(scope => button(`raph-scope-${scope}`, scope, (_e, cx) => { this.scope = scope; this.load(cx); }, this.scope === scope)))
        .child(Input.new(this.query).flex_1().min_w(0).h(28).text_size(12).text_color(t.foreground))))
      .when(this.mode === "list" && this.tab === "Memory" && this.scope === "shared", el => el.child(field(this.scopeID, t)))
      .when(this.mode === "list", el => el.child(h_flex().gap(4)
        .child(button("raph-new", this.tab === "Repositories" ? "Index current folder" : "New", (_e, cx) => {
          if (this.tab !== "Repositories") this.edit(null, cx);
          else { this.actionKey = ctx?.key; this.runCommand(["--quiet", "sync", "--no-embeddings", "--path", ctx?.cwd], cx, 600000); }
        }))))
      .child(div().text_size(11).text_color(t.muted).child(ctx?.cwd ?? "No active space"))
      .child(div().id("raph-results").flex_1().min_h(0).overflow_y_scrollbar().text_size(12).child(panel));
  }
}
