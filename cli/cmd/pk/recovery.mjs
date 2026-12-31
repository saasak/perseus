import { DatabaseSync, backup } from 'node:sqlite';
import { createHash, randomUUID } from 'node:crypto';
import { createReadStream, createWriteStream, mkdtempSync, rmSync, statSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { pipeline } from 'node:stream/promises';

process.umask(0o077);
const { ORIGIN: origin } = process.env;
let file = process.env.PK_DATABASE;
const [, action, confirm] = process.argv;
const prefix = 'PK-IAM-1 ';
const durable = [
  'settings',
  'user',
  'account',
  'passkey',
  'suspended',
  'policies',
  'domains',
  'listings',
  'grants',
];
const ephemeral = ['tickets', 'access', 'challenges', 'session', 'attempts', 'verification'];

function check(ok, message) {
  if (!ok) throw Error(message);
}

function validate(db, schema, requireMaster) {
  check(
    db.prepare(`PRAGMA ${schema}.integrity_check`).get().integrity_check === 'ok',
    'Failed SQLite integrity check',
  );
  check(!db.prepare(`PRAGMA ${schema}.foreign_key_check`).get(), 'Broken foreign keys');
  const setting = (key) =>
    db.prepare(`SELECT value FROM ${schema}.settings WHERE key=?`).get(key)?.value;
  check(setting('origin') === origin, 'Wrong IAM origin');
  if (schema === 'main') check(setting('secret'), 'Missing destination secret');
  if (requireMaster) {
    check(
      db
        .prepare(
          `SELECT 1 FROM ${schema}.user u JOIN ${schema}.account a ON a.userId=u.id
      WHERE u.id=? AND a.providerId='credential' AND a.password IS NOT NULL
      AND NOT EXISTS (SELECT 1 FROM ${schema}.suspended WHERE operator=u.id)`,
        )
        .get(setting('master') ?? null),
      'Backup needs an active administrator',
    );
  }
  check(
    !db
      .prepare(
        `SELECT 1 FROM ${schema}.domains LEFT JOIN ${schema}.policies USING(service)
    WHERE mode IS NULL OR mode NOT IN ('protected','allowed')`,
      )
      .get(),
    'Missing or invalid policy',
  );
}

async function snapshot(path, requireMaster) {
  const reader = new DatabaseSync(file, { readOnly: true });
  try {
    await backup(reader, path);
  } finally {
    reader.close();
  }
  const copy = new DatabaseSync(path);
  try {
    validate(copy, 'main', requireMaster);
    // Restore keeps the destination secret and invalidates every session.
    // Remove those records from the copy, including residual bytes in free pages.
    copy.exec('PRAGMA journal_mode=DELETE; PRAGMA secure_delete=ON; BEGIN');
    for (const table of ephemeral) copy.exec(`DELETE FROM "${table}"`);
    copy.exec(`DELETE FROM settings WHERE key IN ('secret','bootstrapEmail','issuer');
      COMMIT; VACUUM`);
    check(
      copy.prepare('PRAGMA integrity_check').get().integrity_check === 'ok',
      'Invalid snapshot',
    );
  } finally {
    copy.close();
  }
  const hash = createHash('sha256');
  for await (const chunk of createReadStream(path)) hash.update(chunk);
  return prefix + hash.digest('hex') + '\n';
}

async function receive(path) {
  const output = createWriteStream(path, { flags: 'wx' });
  const hash = createHash('sha256');
  const header = Buffer.alloc(prefix.length + 65);
  let count = 0;
  await pipeline(
    process.stdin,
    async function* (input) {
      for await (const chunk of input) {
        const n = chunk.copy(header, count);
        count += n;
        if (chunk.length > n) {
          const body = chunk.subarray(n);
          hash.update(body);
          yield body;
        }
      }
    },
    output,
  );
  check(header.toString() === prefix + hash.digest('hex') + '\n', 'Backup checksum mismatch');
}

async function restore(path, temp) {
  check(origin === 'https://' + confirm, 'Confirmation does not match the selected IAM host');
  await receive(path);
  const db = new DatabaseSync(file);
  try {
    db.exec('PRAGMA trusted_schema=OFF; PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000');
    db.prepare('ATTACH DATABASE ? AS saved').run(path);
    db.exec('BEGIN IMMEDIATE');
    const schema = (name) =>
      db
        .prepare(
          `SELECT name,sql FROM ${name}.sqlite_schema
      WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`,
        )
        .all();
    const current = schema('main');
    const saved = schema('saved');
    // Legacy backups have no WebAuthn credentials. Never preserve credentials
    // belonging to the previous account set when replacing users.
    const legacy = !saved.some(({ name }) => name === 'passkey');
    const expected = legacy ? current.filter(({ name }) => name !== 'passkey') : current;
    check(
      current.length ===
        durable.length +
          ephemeral.length -
          Number(!current.some(({ name }) => name === 'passkey')) &&
        current.every(({ name }) => durable.includes(name) || ephemeral.includes(name)) &&
        JSON.stringify(expected) === JSON.stringify(saved),
      'Incompatible IAM schema',
    );
    validate(db, 'saved', true);
    check(
      db.prepare("SELECT value FROM main.settings WHERE key='origin'").get()?.value === origin,
      'Wrong destination origin',
    );
    // A missing hostname is public by default. Never silently remove protection.
    check(
      !db
        .prepare(
          `SELECT host FROM main.domains JOIN main.policies USING(service) WHERE mode='protected'
      EXCEPT SELECT host FROM saved.domains JOIN saved.policies USING(service) WHERE mode='protected'`,
        )
        .get(),
      'Restore would make a protected hostname public. Review host policies first.',
    );

    // A separate reader sees the last committed state while our write lock
    // excludes competing writers. Keep the rescue copy even if commit fails.
    const before = join(
      process.env.PK_STATE_SOCKET ? '/data' : dirname(file),
      'pre-restore-' + randomUUID() + '.pk',
    );
    const previous = join(temp, 'before.sqlite');
    const header = await snapshot(previous, false);
    await pipeline(
      (async function* () {
        yield header;
        yield* createReadStream(previous);
      })(),
      createWriteStream(before, { flags: 'wx', flush: true }),
    );
    console.error('Pre-restore snapshot saved to ' + before);
    for (const table of [...ephemeral, ...durable.toReversed()]) {
      if (table === 'passkey' && !current.some(({ name }) => name === 'passkey')) continue;
      if (table === 'settings') db.exec("DELETE FROM main.settings WHERE key <> 'secret'");
      else db.exec(`DELETE FROM main."${table}"`);
    }
    // Keep the destination signing secret used by the running IAM process.
    for (const table of durable) {
      if (table === 'passkey' && legacy) continue;
      const filter =
        table === 'settings' ? " WHERE key NOT IN ('secret','bootstrapEmail','issuer')" : '';
      db.exec(`INSERT INTO main."${table}" SELECT * FROM saved."${table}"${filter}`);
    }
    validate(db, 'main', true);
    db.exec('COMMIT');
  } finally {
    db.close();
  } // Closing rolls back any uncommitted changes.
}

async function run() {
  check(statSync(file).isFile() && origin, 'Missing IAM database or origin');
  const temp = mkdtempSync(join(dirname(file), '.pk-recovery-'));
  const path = join(temp, 'iam.sqlite');
  try {
    if (action === 'backup') {
      process.stdout.write(await snapshot(path, true));
      await pipeline(createReadStream(path), process.stdout);
    } else if (action === 'restore') await restore(path, temp);
    else throw Error('Unknown recovery operation');
  } finally {
    rmSync(temp, { recursive: true, force: true });
  }
}
async function recover() {
  if (process.env.PK_STATE_SOCKET) {
    const { withState } = await import('./src/lib/server/cluster.js');
    const dir = mkdtempSync('/dev/shm/pk-recovery-');
    file = join(dir, 'state.sqlite');
    try {
      await withState(run, { initialize: action === 'restore', file });
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  } else await run();
  if (action === 'restore') console.log(origin);
}
recover().catch((error) => {
  console.error(error.message);
  process.exitCode = 1;
});
