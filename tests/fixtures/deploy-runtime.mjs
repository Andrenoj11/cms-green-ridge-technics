#!/usr/local/bin/node
// Fake docker/curl used only inside the disposable deployment-test container.
import fs from 'node:fs';
import path from 'node:path';

const command = path.basename(process.argv[1]);
const args = process.argv.slice(2);
const mode = fs.readFileSync('/tmp/deploy-test-mode', 'utf8').trim();
fs.appendFileSync('/tmp/deploy-test-log', JSON.stringify({ command, args, image: process.env.APP_IMAGE ?? null }) + '\n');
const fail = (message, code = 1) => {
  process.stderr.write(message + '\n');
  process.exit(code);
};
const isRollback = () => (process.env.APP_IMAGE ?? '').startsWith('grt-cms:rollback-');

if (command === 'curl') {
  if (mode === 'https-failure') fail('curl: (35) TLS connect error', 35);
  process.exit(0);
}

switch (args[0]) {
  case 'ps':
    if (mode !== 'no-container') console.log('c0ffee');
    break;
  case 'inspect':
    if (args.join(' ').includes('.Mounts')) console.log(mode === 'wrong-volume' ? 'some_other_volume' : 'green-ridge-cms_cms_data');
    else console.log(`sha256:${'a'.repeat(64)}`);
    break;
  case 'image':
    break;
  case 'pull':
    if (mode === 'pull-failure') fail('denied: requested access to the resource is denied');
    break;
  case 'volume':
    console.log('/tmp/cms-volume');
    break;
  case 'exec': {
    const target = path.join('/tmp/cms-volume', path.basename(args.at(-1)));
    if (mode === 'backup-failure') {
      fs.writeFileSync(target, 'partial');
      fail('error: database is locked');
    }
    fs.writeFileSync(target, Buffer.concat([Buffer.from('SQLite format 3\0'), Buffer.alloc(84)]));
    console.log(`Backup written to ${args.at(-1)}`);
    break;
  }
  case 'compose':
    if (args.includes('up')) {
      if (mode === 'rollback-failure') fail('container cms is unhealthy');
      if (mode === 'unhealthy' && !isRollback()) fail('container cms is unhealthy');
    }
    break;
  default:
    fail(`unexpected docker call: ${args.join(' ')}`);
}
