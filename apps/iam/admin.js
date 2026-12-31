import { withState } from './src/lib/server/cluster.js';
import { administer } from './src/lib/server/admin.js';
import { readFileSync } from 'node:fs';

function password() {
  if (process.stdin.isTTY) throw Error('Pipe a password on stdin');
  return readFileSync(0, 'utf8').replace(/\r?\n$/, '');
}

try {
  await withState(() => administer(process.argv.slice(2), password), {
    initialize: process.argv[2] === 'bootstrap',
  });
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
