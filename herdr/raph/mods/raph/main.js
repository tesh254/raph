import { View, div } from "gpui-kit";
import { h_flex, v_flex, Input, InputState } from "gpui-base";
import { exec, focused, layout, props, run, spaces, theme } from "herdr";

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

export default class Raph extends View {
  init(_props, cx) {
    this.tab = "Memory"; this.scope = "project";
    this.query = InputState.new({ placeholder: "Search" });
    this.result = "Select Refresh to load Raph data.";
    this.items = []; this.detail = null;
    this.contextKey = "";
    this.serial = 0;
    cx.timer.every(2000, cx => {
      if (props()?.role === "toggle" || find(layout(), PANEL)?.hidden) return;
      const context = this.context();
      if (context && context.key !== this.contextKey) this.load(cx);
    });
  }
  context() {
    const space = spaces().find(s => s.active);
    if (!space) return null;
    const f = focused();
    const cwd = (f?.space === space.id && f?.cwd) || space.folder;
    if (!cwd) return null;
    return { cwd, on: space.machine ?? null, key: `${space.machine ?? "local"}:${space.id}:${cwd}` };
  }
  load(cx) {
    const context = this.context();
    if (!context) { this.result = "Open a space with a working folder."; cx.notify(); return; }
    this.contextKey = context.key;
    const tab = this.tab, serial = ++this.serial;
    this.result = "Loading…"; this.items = []; this.detail = null; cx.notify();
    const args = tab === "Memory" ? ["--quiet", "--format", "json", "mem", "search", "--scope", this.scope, "--path", context.cwd, "--query", this.query.value(), "--limit", "50"]
      : tab === "Handoffs" ? ["--quiet", "--format", "json", "doc", "list", "--type", "handoff", "--scope", this.scope, "--path", context.cwd, "--query", this.query.value(), "--limit", "50"]
      : ["--quiet", "sync", "--status"];
    cx.spawn(async cx => {
      try {
        const res = await exec("raph", args, { cwd: context.cwd, on: context.on, timeout: 30000 });
        if (serial !== this.serial || this.context()?.key !== context.key) return;
        if (res.code !== 0) this.result = res.stderr.trim() || `Raph exited with code ${res.code}.`;
        else if (tab === "Repositories") this.result = res.stdout.trim() || "Nothing found.";
        else {
          const data = JSON.parse(res.stdout);
          this.items = tab === "Memory" ? (data.matches ?? []).map(item => item.node) : (data ?? []);
          this.result = this.items.length ? "Select an item to read it." : "Nothing found.";
        }
      } catch (error) {
        if (serial !== this.serial) return;
        this.result = `Could not run Raph on this machine: ${String(error.message ?? error)}`;
      }
      cx.notify();
    });
  }
  render() {
    const t = theme();
    if (props()?.role === "toggle") return h_flex().size_full().items_center().bg(t.chrome)
      .child(button("raph-toggle", "□ Raph", () => run("layout.toggle", { id: PANEL }), !find(layout(), PANEL)?.hidden));
    return v_flex().size_full().bg(t.chrome).text_color(t.foreground).p(12).gap(10)
      .child(h_flex().items_center().child(div().font_semibold().text_size(15).child("□ Raph"))
        .child(div().flex_1()).child(button("raph-refresh", "Refresh", (_e, cx) => this.load(cx))))
      .child(h_flex().gap(4).children(["Memory", "Handoffs", "Repositories"].map(tab =>
        button(`raph-${tab}`, tab, (_e, cx) => { this.tab = tab; this.load(cx); }, this.tab === tab))))
      .when(this.tab !== "Repositories", el => el.child(h_flex().gap(4).items_center()
        .children(["project", "global"].map(scope => button(`raph-scope-${scope}`, scope, (_e, cx) => { this.scope = scope; this.load(cx); }, this.scope === scope)))
        .child(Input.new(this.query).flex_1().min_w(0).h(28).text_size(12).text_color(t.foreground))))
      .child(div().text_size(11).text_color(t.muted).child(this.context()?.cwd ?? "No active space"))
      .child(div().id("raph-results").flex_1().min_h(0).overflow_y_scrollbar().text_size(12)
        .child(v_flex().gap(6).child(this.detail
          ? button("raph-back", "← Back", (_e, cx) => { this.detail = null; cx.notify(); })
          : div().text_color(t.muted).child(this.result))
          .when(Boolean(this.detail), el => el.child(div().font_semibold().child(this.detail?.name ?? ""))
            .child(div().child(this.detail?.content ?? "")))
          .when(!this.detail, el => el.children(this.items.map((item, i) =>
            button(`raph-item-${i}`, item.name || item.id || "Untitled", (_e, cx) => { this.detail = item; cx.notify(); }))))));
  }
}
