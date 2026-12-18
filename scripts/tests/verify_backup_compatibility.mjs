// Every historical directory must be registered here and exercised by Go.
// Append new versions without removing or rewriting existing cases.
import { createHash } from 'node:crypto';
import { lstatSync, readFileSync, readdirSync } from 'node:fs';
import { createInterface } from 'node:readline';
import { join } from 'node:path';

const fixtures = new Map([
  ['v1.0.0-beta.9', 'schema83-synthetic.sql'],
  ['v1.0.0-beta.10', 'schema83-synthetic.sql'],
  ['v1.0.0-beta.11', 'schema84-synthetic.sql'],
  ['v1.0.0-beta.12', 'schema84-synthetic.sql'],
]);

const required = new Set();
function group(name, cases = []) {
  const parent = 'TestBackupCompatibility' + name;
  required.add(parent);
  for (const child of cases) required.add(parent + '/' + child);
}

group('FixturesPresent');
group('Deadlines');
group('BootstrapDeadlineOverridesShortTimeout');
group('ManifestV1Validation', [
  'original_and_renamed_filenames_accepted', 'manifest_checksum_mismatch',
  'manifest_size_mismatch', 'manifest_schema_mismatch',
  'manifest_malformed_and_future_version', 'manifest_unsafe_filename',
  'manifest_missing_and_consent_required', 'not_sqlite_and_corrupt_sqlite',
  'future_schema', 'incompatible_schema_and_foreign_key',
]);
group('CurrentSelfBackup', [
  'current_admin_export_raw', 'current_pre-migration_manifest_original',
  'current_pre-migration_manifest_renamed',
]);
group('NegativeHTTP', [
  'raw_backup_without_consent', 'manifest_plus_raw_consent_conflict',
  'checksum_mismatch', 'unsafe_manifest_filename', 'future_schema', 'non_sqlite',
]);
group('UpgradeDirect', fixtures.keys());
group('HTTPMatrix', fixtures.keys());
for (const version of fixtures.keys()) {
  group('HTTPMatrix/' + version, [
    'raw_export_with_consent', 'raw_export_without_consent_rejected',
    'manifest_v1_original_filename', 'manifest_v1_renamed_backup',
    'bootstrap_raw_export_with_consent', 'bootstrap_manifest_v1_renamed_backup',
    'bootstrap_raw_export_without_consent_rejected',
  ]);
}

function checkFixtures() {
  const root = 'cmd/server/testdata/backup-compat';
  if (!lstatSync(root).isDirectory()) throw Error('unsafe fixture root');
  for (const entry of readdirSync(root, { withFileTypes: true })) {
    if (entry.name === 'README.md' && entry.isFile()) continue;
    if (!entry.isDirectory() || !fixtures.has(entry.name)) throw Error('unregistered or unsafe fixture');
  }
  for (const [version, sql] of fixtures) {
    const dir = join(root, version);
    if (!lstatSync(dir).isDirectory()) throw Error('unsafe fixture ' + version);
    const entries = readdirSync(dir, { withFileTypes: true });
    if (entries.length !== 2 || entries.some(e => !e.isFile() || !['provenance.json', sql].includes(e.name))) {
      throw Error('missing or unexpected fixture files for ' + version);
    }
    const meta = JSON.parse(readFileSync(join(dir, 'provenance.json'), 'utf8'));
    const hash = createHash('sha256').update(readFileSync(join(dir, sql))).digest('hex');
    if (meta.application_version !== version || meta.fixture_sql !== sql ||
        meta.synthetic_only !== true || meta.fixture_sql_sha256 !== hash) {
      throw Error('invalid provenance or checksum for ' + version);
    }
  }
}

async function verifyEvents() {
  const server = 'github.com/contabase-app/contabase/cmd/server';
  const started = new Set();
  const passed = new Set();
  let state = 'waiting';
  for await (const line of createInterface({ input: process.stdin, crlfDelay: Infinity })) {
    let event;
    try { event = JSON.parse(line); } catch { throw Error('invalid go test JSON'); }
    const { Package, Action, Test } = event;
    if (Action === 'build-output' && state === 'waiting' && typeof event.ImportPath === 'string') continue;
    if (Package !== server || state === 'done') throw Error('unexpected package or trailing event');
    if (Action === 'fail' || Action === 'skip') throw Error(Action + ': ' + (Test || server));
    if (state === 'waiting') {
      if (Action !== 'start' || Test !== undefined) throw Error('missing package start');
      state = 'running';
    } else if (Action === 'output') {
      if (typeof event.Output !== 'string') throw Error('invalid output event');
    } else if (Action === 'pass' && Test === undefined) {
      state = 'done';
    } else if (typeof Test !== 'string' || !Test.startsWith('TestBackupCompatibility')) {
      throw Error('invalid test event');
    } else if (Action === 'run' && !started.has(Test)) {
      started.add(Test);
    } else if (Action === 'pass' && started.has(Test) && !passed.has(Test)) {
      passed.add(Test);
    } else if (!['pause', 'cont'].includes(Action) || !started.has(Test) || passed.has(Test)) {
      throw Error('unexpected event for ' + Test);
    }
  }
  if (state !== 'done') throw Error('incomplete package execution');
  for (const name of new Set([...required, ...started])) {
    if (!passed.has(name)) throw Error('missing run/pass for ' + name);
  }
}

try {
  checkFixtures();
  await verifyEvents();
  console.log('backup compatibility gate passed: ' + required.size +
    ' mandatory groups and cases, ' + fixtures.size + ' historical versions verified');
} catch (err) {
  console.error('backup compatibility gate: ' + err.message);
  process.exitCode = 1;
}
