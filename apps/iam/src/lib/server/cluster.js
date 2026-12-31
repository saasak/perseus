import { createConnection } from 'node:net';
import { createInterface } from 'node:readline';
import { AsyncLocalStorage } from 'node:async_hooks';

// Only JSON rows are persistent in global mode. The local in-memory database
// gives Better Auth and the dashboard the same constraints as standalone IAM.
export const transaction = new AsyncLocalStorage();
const tables = [
  'settings',
  'user',
  'account',
  'passkey',
  'suspended',
  'policies',
  'domains',
  'listings',
  'grants',
  'session',
  'challenges',
  'tickets',
  'access',
  'attempts',
  'verification',
];

export function hydrate(db, state) {
  if (state.version !== 1 || state.origin !== process.env.ORIGIN) throw Error('Wrong IAM state');
  db.exec('BEGIN; DELETE FROM settings');
  for (const name of tables) {
    const rows = state.tables[name];
    if (!Array.isArray(rows)) throw Error('Missing IAM table');
    const columns = db
      .prepare('PRAGMA table_info("' + name + '")')
      .all()
      .map((c) => c.name);
    const insert = db.prepare(
      'INSERT INTO "' + name + '" VALUES (' + columns.map(() => '?').join(',') + ')',
    );
    for (const row of rows) {
      if (
        Object.keys(row).length !== columns.length ||
        !columns.every((c) => Object.hasOwn(row, c))
      )
        throw Error('Incompatible IAM state');
      insert.run(...columns.map((c) => row[c]));
    }
  }
  db.exec('COMMIT');
}

function serialize({ db, origin, setting }) {
  if (!setting('master') || !setting('secret') || setting('origin') !== origin)
    throw Error('Uninitialized IAM');
  const rows = Object.fromEntries(
    tables.map((name) => [name, db.prepare('SELECT * FROM "' + name + '"').all()]),
  );
  return JSON.stringify({ version: 1, origin, tables: rows });
}

// Reuse prepared statements only when the locked state is byte-for-byte
// identical. A failed commit or another replica's write discards this view.
let cached;

// Only an explicit SSH bootstrap or restore can create a missing state key.
export async function withState(fn, { initialize = false, probe = false, file = ':memory:' } = {}) {
  if (!process.env.PK_STATE_SOCKET) return fn();
  const socket = createConnection(process.env.PK_STATE_SOCKET);
  socket.setTimeout(15000, () => socket.destroy(new Error('IAM state timeout')));
  const lines = createInterface({ input: socket })[Symbol.asyncIterator]();
  let app;
  try {
    const { value: before } = await lines.next();
    if (probe && before === 'null') {
      socket.write('\n');
      if ((await lines.next()).value !== 'ok') throw Error('IAM state unavailable');
      return new Response(null, { status: 204 });
    }
    if (!before || (before === 'null' && !initialize)) throw Error('IAM state unavailable');
    const { open } = await import('./store.js');
    if (file === ':memory:' && cached?.bytes === before) {
      app = cached.app;
      cached = undefined;
    } else {
      app = await open(file, JSON.parse(before));
    }
    // Keep expired challenges, attempts and sessions out of the bounded blob.
    const now = Date.now();
    const iso = new Date(now).toISOString();
    app.db.prepare('DELETE FROM challenges WHERE expires<=?').run(now);
    app.db.prepare('DELETE FROM attempts WHERE until<=?').run(now);
    app.db.prepare('DELETE FROM verification WHERE expiresAt<=?').run(iso);
    app.db.prepare('DELETE FROM session WHERE expiresAt<=?').run(iso);
    const result = await transaction.run(app, fn);
    if (app.db.isTransaction) throw Error('Uncommitted IAM state');
    const after = serialize(app);
    socket.write((after === before ? '' : after) + '\n');
    if ((await lines.next()).value !== 'ok') throw Error('IAM state commit failed');
    if (file === ':memory:') {
      cached?.app.db.close();
      cached = { bytes: after, app };
      app = undefined;
    }
    return result;
  } finally {
    socket.destroy();
    app?.db.close();
  }
}
