import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, mkdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { listArgs, saveArgs, deleteArgs } from '../mods/raph/model.js';

const bin = process.env.RAPH_TEST_BIN ? resolve(process.env.RAPH_TEST_BIN) : '';
test('panel commands create, edit, list and retire memory and handoffs', { skip: !bin && !process.env.CI }, () => {
  if (!bin) throw new Error('RAPH_TEST_BIN must be set in CI');
  const home = mkdtempSync(join(tmpdir(), 'raph-herdr-test-'));
  const cwd = join(home, 'project'); mkdirSync(cwd);
  const env = { ...process.env, HOME: home, RAPH_AUTO_UPDATE: '0' };
  const call = args => JSON.parse(execFileSync(bin, args, { cwd, env, encoding: 'utf8', timeout: 30000 }));
  try {
    const scope = 'shared', scopeID = 'test-team';
    const create = saveArgs({ tab:'Memory', scope, scopeID, cwd, title:'Test memory', content:'first', key:'herdr/one' });
    create.splice(create.indexOf('--'), 0, '--tag', '"one,two"');
    const first = call(create).record;
    const list = call(listArgs('Memory', scope, scopeID, cwd, ''));
    assert.equal(list.matches.length, 1);
    const edited = call(saveArgs({ tab:'Memory', scope, scopeID, cwd, title:'Edited', content:'second', item:first })).record;
    assert.equal(edited.node.id, first.node.id);
    assert.equal(edited.revision, first.revision + 1);
    assert.equal(edited.node.content, 'second');
    assert.deepEqual(edited.display_tags, first.display_tags);
    call(deleteArgs('Memory', edited));
    assert.equal(call(listArgs('Memory', scope, scopeID, cwd, '')).matches?.length ?? 0, 0);
    const firstDoc = call(saveArgs({ tab:'Handoffs', scope:'project', cwd, title:'Same title', content:'first', key:'herdr/one' })).node;
    const secondDoc = call(saveArgs({ tab:'Handoffs', scope:'project', cwd, title:'Same title', content:'second', key:'herdr/two' })).node;
    assert.notEqual(firstDoc.id, secondDoc.id);
    assert.equal(call(listArgs('Handoffs','project','',cwd,'')).length, 2);
    const updated = call(saveArgs({ tab:'Handoffs', scope:'project', cwd, title:'Updated', content:'new handoff', item:firstDoc })).node;
    assert.equal(updated.id, firstDoc.id);
    assert.equal(updated.content, 'new handoff');
    call(deleteArgs('Handoffs', updated));
    assert.equal(call(listArgs('Handoffs','project','',cwd,'')).length, 1);
    const status = call(listArgs('Repositories','project','',cwd,''));
    assert.equal(typeof status.running, 'boolean');
    assert.ok(Array.isArray(status.repositories));
  } finally { rmSync(home, { recursive:true, force:true }); }
});
