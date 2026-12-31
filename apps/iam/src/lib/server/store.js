import { transaction, hydrate } from './cluster.js';
import { DatabaseSync } from 'node:sqlite';
import { randomBytes, createHash } from 'node:crypto';
import { passkey } from '@better-auth/passkey';
import { betterAuth } from 'better-auth';
import { getMigrations } from 'better-auth/db/migration';

export const random = () => randomBytes(32).toString('base64url');
export const digest = (value) => createHash('sha256').update(value).digest('hex');
export const validHost = (host) =>
  typeof host === 'string' &&
  host.length <= 253 &&
  /^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$/.test(host);

let ready;
export function store() {
  if (process.env.PK_STATE_SOCKET) {
    const app = transaction.getStore();
    if (!app) throw Error('Missing IAM transaction');
    return app;
  }
  return (ready ??= open(process.env.PK_DATABASE));
}

export async function open(PK_DATABASE, state) {
  const { ORIGIN } = process.env;
  const url = new URL(ORIGIN);
  if (!PK_DATABASE || !validHost(url.hostname) || ORIGIN !== 'https://' + url.hostname)
    throw Error('Set PK_DATABASE and an HTTPS ORIGIN');
  process.umask(0o077);
  const db = new DatabaseSync(PK_DATABASE);
  db.exec(`PRAGMA busy_timeout=5000; PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;
    CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);`);
  const setting = (key) => db.prepare('SELECT value FROM settings WHERE key=?').get(key)?.value;
  db.prepare("INSERT OR IGNORE INTO settings VALUES ('secret',?),('origin',?)").run(
    random(),
    ORIGIN,
  );
  if (setting('origin') !== ORIGIN) throw Error('Database belongs to a different IAM origin');
  const options = {
    database: db,
    plugins: [
      passkey({
        rpName: 'Perseus Kluster',
        rpID: url.hostname,
        origin: ORIGIN,
        authenticatorSelection: { residentKey: 'required', userVerification: 'required' },
      }),
    ],
    baseURL: ORIGIN,
    secret: state?.tables.settings.find((row) => row.key === 'secret')?.value ?? setting('secret'),
    emailAndPassword: { enabled: true, minPasswordLength: 12, autoSignIn: false },
    session: { expiresIn: 28800, disableSessionRefresh: true },
    // Supply our own __Host- prefix. Better Auth otherwise prepends __Secure-.
    advanced: {
      cookiePrefix: '__Host-perseus',
      useSecureCookies: false,
      defaultCookieAttributes: { secure: true },
    },
  };
  const migration = await getMigrations(options);
  await migration.runMigrations();
  db.exec(`
    CREATE TRIGGER IF NOT EXISTS first_master AFTER INSERT ON user
      WHEN NEW.email=(SELECT value FROM settings WHERE key='bootstrapEmail')
        AND NOT EXISTS (SELECT 1 FROM settings WHERE key='master')
      BEGIN
        INSERT INTO settings VALUES ('master',NEW.id);
        DELETE FROM settings WHERE key='bootstrapEmail';
      END;
    CREATE TABLE IF NOT EXISTS domains (host TEXT PRIMARY KEY, service TEXT NOT NULL);
    CREATE TABLE IF NOT EXISTS policies (
      service TEXT PRIMARY KEY, mode TEXT NOT NULL DEFAULT 'allowed' CHECK(mode IN ('allowed','protected'))
    );
    -- Before policies existed, every registered service required a grant.
    INSERT OR IGNORE INTO policies(service,mode) SELECT DISTINCT service,'protected' FROM domains;
    CREATE TABLE IF NOT EXISTS listings (
      service TEXT PRIMARY KEY, name TEXT NOT NULL, visible INTEGER NOT NULL CHECK(visible IN (0,1))
    );
    CREATE TABLE IF NOT EXISTS grants (operator TEXT REFERENCES user(id), service TEXT, PRIMARY KEY(operator,service));
    CREATE TABLE IF NOT EXISTS challenges (id TEXT PRIMARY KEY, host TEXT REFERENCES domains(host), proof TEXT, expires INTEGER);
    CREATE TABLE IF NOT EXISTS tickets (code TEXT PRIMARY KEY, challenge TEXT REFERENCES challenges(id) ON DELETE CASCADE,
      sid TEXT REFERENCES session(id) ON DELETE CASCADE);
    CREATE TABLE IF NOT EXISTS access (key TEXT PRIMARY KEY, host TEXT REFERENCES domains(host),
      sid TEXT REFERENCES session(id) ON DELETE CASCADE);
    CREATE TABLE IF NOT EXISTS suspended (
      operator TEXT PRIMARY KEY REFERENCES user(id) ON DELETE CASCADE
    );
    CREATE TRIGGER IF NOT EXISTS suspend_sessions AFTER INSERT ON suspended
      BEGIN DELETE FROM session WHERE userId=NEW.operator; END;
    -- A password check can finish after the account was suspended.
    CREATE TRIGGER IF NOT EXISTS block_suspended_session AFTER INSERT ON session
      WHEN EXISTS (SELECT 1 FROM suspended WHERE operator=NEW.userId)
      BEGIN DELETE FROM session WHERE id=NEW.id; END;
    CREATE TABLE IF NOT EXISTS attempts (email TEXT PRIMARY KEY, count INTEGER, until INTEGER);
  `);
  if (state) {
    hydrate(db, state);
    if (setting('origin') !== ORIGIN || !setting('master') || !setting('secret'))
      throw Error('Invalid IAM state');
  }
  const auth = betterAuth(options);
  // Reuse compiled statements. SQLite sees CLI commits on the next read.
  const lookup = db.prepare(
    'SELECT mode FROM domains LEFT JOIN policies USING(service) WHERE host=?',
  );
  const policy = (host) => lookup.get(host)?.mode;
  const grant = db.prepare(
    'SELECT 1 FROM grants JOIN domains USING(service) WHERE operator=? AND host=?',
  );
  const allowed = (id, host) => grant.get(id, host);
  const catalog = `SELECT service,host,mode,coalesce(name,service) AS name,coalesce(visible,1) AS visible
    FROM domains JOIN policies USING(service) LEFT JOIN listings USING(service)`;
  const apps = (operator) =>
    db
      .prepare(
        catalog +
          ` WHERE coalesce(visible,1)=1 AND (mode='allowed' OR EXISTS (
      SELECT 1 FROM grants g WHERE g.service=domains.service AND g.operator=?
    )) ORDER BY name COLLATE NOCASE,host`,
      )
      .all(operator);
  const directory = () => db.prepare(catalog + ' ORDER BY service,host').all();
  return { db, auth, setting, policy, allowed, apps, directory, origin: ORIGIN };
}
