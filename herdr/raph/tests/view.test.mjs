import test from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import { readFile } from 'node:fs/promises';
import * as model from '../mods/raph/model.js';

const clicks = new Map();
function element() {
  let id;
  const obj = new Proxy({}, { get(_target, key) {
    if (key === 'id') return value => { id = value; return obj; };
    if (key === 'on_click') return cb => { clicks.set(id, cb); return obj; };
    if (key === 'when') return (condition, fn) => { if (condition) fn(obj); return obj; };
    return () => obj;
  }});
  return obj;
}
const state = options => { let value = options?.value ?? ''; return { value: () => value, set_value: next => { value = next; }, on: () => true }; };
const tasks = [];
const cx = { notify() {}, timer: { every() {} }, spawn(fn) { const task = Promise.resolve().then(() => fn(cx)); tasks.push(task); return task; } };
const context = vm.createContext({ console, Date, Math });
const fake = {
  execCalls: [],
  'gpui-kit': { View: class {}, div: element },
  'gpui-base': { h_flex: element, v_flex: element, Input: { new: element }, Textarea: { new: element }, InputState: { new: state }, TextareaState: { new: state } },
  'herdr': {
    agents: () => [{ address:'t1', space:'s1', status:'idle', program:{name:'Test agent'} }],
    spaces: () => [{active:true, id:'s1', folder:'/repo', machine:null}], focused: () => ({space:'s1', cwd:'/repo'}),
    layout: () => ({id:'root'}), props: () => ({}), theme: () => ({}), run: () => {},
    exec: async (_bin, args) => { fake.execCalls.push(args); return {code:0, stdout:'{"matches":[]}', stderr:''} },
    hc: async args => { fake.sent = args; return {code:0, stderr:''}; },
  },
  './model.js': model,
};
const source = await readFile(new URL('../mods/raph/main.js', import.meta.url), 'utf8');
const module = new vm.SourceTextModule(source, { context });
await module.link(async name => {
  const values = fake[name];
  if (!values) throw new Error(`Unknown import ${name}`);
  return new vm.SyntheticModule(Object.keys(values), function () { for (const [key,value] of Object.entries(values)) this.setExport(key,value); }, {context});
});
await module.evaluate();
const Raph = module.namespace.default;

test('all interaction views render and an explicit share targets an idle same-space agent', async () => {
  const view = new Raph(); view.init({}, cx); view.render();
  view.contextKey = view.context().key;
  const memory = { node: {id:'m1', name:'Memory', content:'text'}, scope_type:'shared', scope_id:'team', memory_key:'key' };
  view.actionKey = view.context().key;
  for (const tab of ['Memory', 'Handoffs', 'Repositories']) {
    view.tab = tab;
    view.detail = tab === 'Repositories' ? { path: '/repo' } : (tab === 'Memory' ? memory : { id: 'd1', name: 'Handoff', content: 'text' });
    for (const mode of ['list','detail','edit','confirm','share']) { view.mode = mode; assert.doesNotThrow(() => view.render()); }
  }
  view.tab = 'Memory'; view.detail = memory; view.mode = 'list'; view.render();
  assert.ok(clicks.has('raph-agent-0'));
  clicks.get('raph-agent-0')(null, cx);
  await Promise.all(tasks);
  assert.deepEqual(Array.from(fake.sent.slice(0, 4)), ['send','--if','idle','t1']);
  assert.match(fake.sent[4], /m1/);
  assert.equal(view.mode, 'detail');
});

test('changed space prevents a delete from running', () => {
  const view = new Raph(); view.init({}, cx); view.actionKey = 'different';
  fake.execCalls.length = 0;
  view.runCommand(['mem','rm','danger'], cx);
  assert.match(view.error, /changed/);
  assert.equal(view.busy, false);
  assert.equal(fake.execCalls.length, 0);
});

test('new handoff saves generate distinct keys', async () => {
  const view = new Raph(); view.init({}, cx);
  view.tab = 'Handoffs';
  view.title = { value: () => 'Status', on: () => true };
  view.content = { value: () => 'work', on: () => true };
  view.contextKey = view.context().key;
  view.actionKey = view.context().key;
  fake.execCalls.length = 0;
  view.save(cx);
  await Promise.all(tasks.splice(0));
  view.save(cx);
  await Promise.all(tasks.splice(0));
  const keyOf = args => args[args.indexOf('--key') + 1];
  const first = keyOf(fake.execCalls[0]);
  const second = keyOf(fake.execCalls[2]);
  assert.match(first, /^herdr\//);
  assert.match(second, /^herdr\//);
  assert.notEqual(first, second);
});
