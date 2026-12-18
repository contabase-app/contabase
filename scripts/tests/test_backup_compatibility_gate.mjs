// Replay a real successful go test -json stream through an isolated copy of
// the shell gate. Neither the original fixtures nor the release gate has a
// switch that allows supplying synthetic results.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { cpSync, mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const events = readFileSync(0, 'utf8').trim().split('\n').map(line => JSON.parse(line));
const leaf = 'TestBackupCompatibilityHTTPMatrix/v1.0.0-beta.10/bootstrap_manifest_v1_renamed_backup';
const root = mkdtempSync(join(tmpdir(), 'backup-gate-controls-'));
const fixtureRoot = 'cmd/server/testdata/backup-compat';
const fixtures = join(root, fixtureRoot);
const scripts = join(root, 'scripts/tests');

function replay(label, input, expected = 1, processExit = 0) {
  const json = typeof input === 'string' ? input : input.map(event => JSON.stringify(event)).join('\n') + '\n';
  writeFileSync(join(root, 'events'), json);
  const result = spawnSync('bash', ['scripts/tests/test_backup_compatibility.sh'], {
    cwd: root, encoding: 'utf8',
    env: { ...process.env, PATH: root + ':' + process.env.PATH, TEST_EXIT: String(processExit) },
  });
  assert.equal(result.status, expected, label + ': ' + result.stderr);
  console.log(label + ' exit=' + result.status);
}

try {
  mkdirSync(scripts, { recursive: true });
  for (const name of ['test_backup_compatibility.sh', 'verify_backup_compatibility.mjs']) {
    cpSync(join(import.meta.dirname, name), join(scripts, name));
  }
  cpSync(fixtureRoot, fixtures, { recursive: true });
  writeFileSync(join(root, 'go'), '#!/bin/sh\ncat events\nexit "$TEST_EXIT"\n', { mode: 0o700 });
  replay('complete evidence', events, 0);
  replay('parents only', events.filter(e => !e.Test?.includes('/')));
  replay('missing version', events.filter(e => !e.Test?.includes('/v1.0.0-beta.10')));
  replay('missing case', events.filter(e => e.Test !== leaf));
  replay('missing run', events.filter(e => e.Test !== leaf || e.Action !== 'run'));
  for (const Action of ['skip', 'fail']) {
    replay(Action, events.map(e => e.Test === leaf && e.Action === 'pass' ? { ...e, Action } : e));
  }
  replay('interrupted', events.slice(0, Math.floor(events.length / 2)), 1, 130);
  replay('failed subprocess with complete events', events, 1, 2);
  replay('incomplete', events.slice(0, -1));
  replay('invalid JSON', '{');
  const dir = join(fixtures, 'v1.0.0-beta.10');
  renameSync(dir, join(root, 'held'));
  replay('missing fixture', events);
  renameSync(join(root, 'held'), dir);
  const sql = join(dir, 'schema83-synthetic.sql');
  writeFileSync(sql, '\n', { flag: 'a' });
  replay('checksum mismatch', events);
  cpSync(join(fixtureRoot, 'v1.0.0-beta.10/schema83-synthetic.sql'), sql);
  replay('restored control', events, 0);
  cpSync(dir, join(fixtures, 'unregistered-version'), { recursive: true });
  replay('uncovered fixture', events);
} finally {
  rmSync(root, { recursive: true, force: true });
}
