import test from 'node:test';
import assert from 'node:assert/strict';
import { listArgs, saveArgs, deleteArgs, sharePrompt } from '../mods/raph/model.js';

const memory = { node: { id: 'mem-1', name: 'Example', content: 'old' }, scope_type: 'shared', scope_id: 'team', knowledge_type: 'workflow', memory_key: 'stable', display_tags: ['keep'] };
test('shared lookup requires and passes an explicit scope', () => {
  assert.throws(() => listArgs('Memory', 'shared', '', '/repo', ''), /Shared scope/);
  assert.deepEqual(listArgs('Memory', 'shared', 'team', '/repo', '').slice(-2), ['--scope-id', 'team']);
});
test('editing memory preserves its identity, scope, and tags', () => {
  const args = saveArgs({ tab: 'Memory', scope: 'shared', scopeID: 'other', cwd: '/repo', title: 'Title', content: '  line\nline  ', item: memory });
  assert.equal(args[args.indexOf('--scope-id') + 1], 'team');
  assert.equal(args[args.indexOf('--key') + 1], 'stable');
  assert.equal(args[args.indexOf('--type') + 1], 'workflow');
  assert.equal(args[args.indexOf('--tag') + 1], 'keep');
  assert.equal(args.at(-1), '  line\nline  ');
});
test('handoff saves pass the provided key through and require one for new documents', () => {
  const args = saveArgs({ tab: 'Handoffs', scope: 'project', cwd: '/repo', title: 'Status', content: 'work', key: 'herdr/unique' });
  assert.equal(args[args.indexOf('--key') + 1], 'herdr/unique');
  assert.throws(() => saveArgs({ tab: 'Handoffs', scope: 'project', cwd: '/repo', title: 'Status', content: 'work' }), /Key/);
});
test('destructive actions use the selected ID and sharing identifies it', () => {
  assert.deepEqual(deleteArgs('Memory', memory).slice(-2), ['--', 'mem-1']);
  assert.match(sharePrompt('Memory', memory), /mem-1/);
  assert.match(sharePrompt('Handoffs', { id: 'doc-1' }), /doc-1/);
  assert.deepEqual(deleteArgs('Handoffs', { id: 'doc-1' }).slice(-2), ['--', 'doc-1']);
});
test('content is passed as a single positional argument', () => {
  const content = '$(touch /tmp/never)\n--help';
  const args = saveArgs({ tab: 'Handoffs', scope: 'project', cwd: '/repo', title: 'Status', content, item: { id: 'doc-1' } });
  assert.deepEqual(args.slice(-3), ['--', 'doc-1', content]);
});
test("handoff content '-' is rejected because the CLI reads it as stdin", () => {
  assert.throws(() => saveArgs({ tab: 'Handoffs', scope: 'project', cwd: '/repo', title: 'Status', content: '-', key: 'herdr/one' }), /stdin/);
});
