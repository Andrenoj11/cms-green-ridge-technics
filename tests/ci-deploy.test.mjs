// Tests deploy/ci-deploy.sh with fake docker/curl. Run only with the disposable
// Docker command in deploy/CI-CD.md; no Docker socket is mounted.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { spawnSync } from 'node:child_process';
import test, { beforeEach } from 'node:test';

if (process.env.GRT_DEPLOY_TEST_CONTAINER !== '1' || process.platform !== 'linux' || process.getuid() !== 0) {
  throw new Error('Run these tests inside the disposable Node Docker container.');
}
for (const command of ['docker', 'curl']) {
  fs.copyFileSync('/workspace/tests/fixtures/deploy-runtime.mjs', `/usr/bin/${command}`);
  fs.chmodSync(`/usr/bin/${command}`, 0o755);
}

const state = '/var/lib/green-ridge-cms-deploy';
const backups = `${state}/backups`;
const volumeDir = '/tmp/cms-volume';
const previousId = 'a'.repeat(64);
const digest = `sha256:${'b'.repeat(64)}`;
const image = `ghcr.io/andrenoj11/cms-green-ridge-technics@${digest}`;
const previous = `grt-cms:rollback-${previousId}`;

const run = (input = digest, args = []) => spawnSync('/bin/bash', ['/workspace/deploy/ci-deploy.sh', ...args], {
  input: input + '\n', encoding: 'utf8', timeout: 20000,
});
const log = () => fs.readFileSync('/tmp/deploy-test-log', 'utf8').trim().split('\n').filter(Boolean).map(JSON.parse);
const dockerCalls = (sub) => log().filter(e => e.command === 'docker' && e.args[0] === sub);
const composeUps = () => dockerCalls('compose').filter(e => e.args.includes('up'));
const backupFiles = () => fs.readdirSync(backups).filter(f => f.endsWith('.db')).sort();
const setMode = (mode) => fs.writeFileSync('/tmp/deploy-test-mode', mode);

beforeEach(() => {
  setMode('success');
  fs.writeFileSync('/tmp/deploy-test-log', '');
  fs.rmSync(state, { recursive: true, force: true });
  fs.rmSync(volumeDir, { recursive: true, force: true });
  fs.mkdirSync(volumeDir);
  fs.mkdirSync('/etc/green-ridge-cms-ci', { recursive: true });
  fs.writeFileSync('/etc/green-ridge-cms-ci/cms.env', 'CMS_PUBLIC_URL=https://187.124.139.202\n');
});

test('invalid references and shell payloads are rejected before Docker is called', () => {
  for (const value of ['latest', `ghcr.io/other/project@${digest}`, `${digest}; touch /tmp/grt-injected`, 'sha256:abc', '']) {
    const result = run(value);
    assert.notEqual(result.status, 0);
  }
  assert.match(run('invalid').stderr, /Invalid image digest\./);
  assert.deepEqual(log(), []);
  assert.equal(fs.existsSync('/tmp/grt-injected'), false);
});

test('command arguments are rejected', () => {
  assert.notEqual(run(digest, ['anything']).status, 0);
  assert.deepEqual(log(), []);
});

test('successful deployment backs up with the old container, then switches and checks Caddy', () => {
  const result = run();
  assert.equal(result.status, 0, result.stderr);
  const calls = log();
  const order = (predicate) => calls.findIndex(predicate);
  const pull = order(e => e.args[0] === 'pull');
  const backup = order(e => e.args[0] === 'exec');
  const up = order(e => e.args[0] === 'compose' && e.args.includes('up'));
  assert.deepEqual(calls[pull].args, ['pull', image]);
  assert.deepEqual(calls[backup].args.slice(0, 4), ['exec', 'c0ffee', 'grt-cms', 'backup']);
  assert.ok(pull < backup && backup < up, 'pull, then backup, then switch');

  const ups = composeUps();
  assert.equal(ups.length, 1);
  assert.equal(ups[0].image, image);
  assert.ok(ups[0].args.includes('--no-deps') && ups[0].args.includes('--wait'));
  assert.deepEqual(ups[0].args.slice(0, 7), ['compose', '--env-file', '/dev/null', '-p', 'green-ridge-cms', '-f', '/etc/green-ridge-cms-ci/compose.yaml']);

  const curl = calls.at(-1);
  assert.equal(curl.command, 'curl');
  assert.ok(curl.args.includes('--fail'));
  assert.equal(curl.args[curl.args.indexOf('--connect-to') + 1], '187.124.139.202:443:127.0.0.1:443');
  assert.equal(curl.args.at(-1), 'https://187.124.139.202/healthz');

  const files = backupFiles();
  assert.equal(files.length, 1);
  assert.match(files[0], new RegExp(`^cms-\\d{8}T\\d{6}Z-${previousId}\\.db$`));
  assert.equal(fs.statSync(`${backups}/${files[0]}`).mode & 0o777, 0o600);
  assert.deepEqual(fs.readdirSync(volumeDir), [], 'backup is moved out of the data volume');
  assert.equal(fs.readFileSync(`${state}/last-backup`, 'utf8').trim(), `${backups}/${files[0]}`);
  assert.equal(fs.readFileSync(`${state}/current-image`, 'utf8').trim(), image);
  assert.equal(fs.readFileSync(`${state}/previous-image`, 'utf8').trim(), previous);
});

test('only the newest 10 backups are kept', () => {
  fs.mkdirSync(backups, { recursive: true });
  for (let i = 0; i < 12; i++) {
    fs.writeFileSync(`${backups}/cms-20200101T0000${String(i).padStart(2, '0')}Z-${previousId}.db`, 'old');
  }
  fs.writeFileSync(`${backups}/keep-me.txt`, 'not a deploy backup');
  const result = run();
  assert.equal(result.status, 0, result.stderr);
  const files = backupFiles();
  assert.equal(files.length, 10);
  assert.equal(files.filter(f => f.startsWith('cms-2020')).length, 9);
  assert.equal(files[0], `cms-20200101T000003Z-${previousId}.db`);
  assert.ok(fs.existsSync(`${backups}/keep-me.txt`));
});

test('registry failure changes nothing and takes no backup', () => {
  setMode('pull-failure');
  assert.notEqual(run().status, 0);
  assert.equal(composeUps().length, 0);
  assert.equal(dockerCalls('exec').length, 0);
  assert.deepEqual(backupFiles(), []);
});

test('backup failure stops before switching and cleans the partial file', () => {
  setMode('backup-failure');
  const result = run();
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /Database backup failed/);
  assert.equal(composeUps().length, 0);
  assert.deepEqual(fs.readdirSync(volumeDir), []);
  assert.deepEqual(backupFiles(), []);
});

for (const mode of ['no-container', 'wrong-volume']) {
  test(`${mode}: refuses before pulling`, () => {
    setMode(mode);
    assert.notEqual(run().status, 0);
    assert.equal(dockerCalls('pull').length, 0);
    assert.equal(composeUps().length, 0);
  });
}

test('missing runtime env file refuses before Docker is called', () => {
  fs.rmSync('/etc/green-ridge-cms-ci/cms.env');
  const result = run();
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /cms\.env/);
  assert.deepEqual(log(), []);
});

for (const mode of ['unhealthy', 'https-failure']) {
  test(`${mode}: restores the previous image, keeps the backup and still fails`, () => {
    setMode(mode);
    const result = run();
    assert.notEqual(result.status, 0);
    assert.deepEqual(composeUps().map(e => e.image), [image, previous]);
    assert.equal(fs.readFileSync(`${state}/current-image`, 'utf8').trim(), previous);
    assert.match(result.stderr, /Previous image restored/);
    assert.equal(backupFiles().length, 1);
    assert.match(result.stderr, new RegExp(`database as it was before this deployment is in ${backups}/cms-`));
  });
}

test('failed rollback is reported explicitly', () => {
  setMode('rollback-failure');
  const result = run();
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /ROLLBACK FAILED/);
});
