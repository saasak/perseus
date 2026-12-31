import { store, validHost } from './store.js';
import { hashPassword } from 'better-auth/crypto';

function check(value, message) {
  if (!value) throw Error(message);
}
export async function administer([cmd, arg, ...rest], readPassword) {
  function password() {
    const value = readPassword();
    check(
      typeof value === 'string' &&
        value.length >= 12 &&
        value.length <= 128 &&
        !/[\r\n]/.test(value),
      'Expected 12–128 characters on one line',
    );
    return value;
  }
  const { db, auth, setting, origin, directory } = await store();
  const email = arg?.toLowerCase();
  const user = () => db.prepare('SELECT id FROM user WHERE email=?').get(email)?.id;
  const master = setting('master');
  const normalize = (host) => host?.toLowerCase().replace(/\.$/, '');
  const resolve = (target) => {
    const host = normalize(target);
    if (!validHost(host)) return target;
    return db.prepare('SELECT service FROM domains WHERE host=?').get(host)?.service ?? host;
  };
  if (['listing', 'policy', 'add-domains'].includes(cmd)) arg = resolve(arg);
  if (cmd === 'apps') {
    console.log(JSON.stringify(directory()));
    return;
  }
  if (cmd === 'listing') {
    const [mode, raw] = rest;
    const name = raw?.trim();
    check(
      rest.length === 2 &&
        ['show', 'hide'].includes(mode) &&
        name &&
        name.length <= 64 &&
        !/[\x00-\x1f\x7f]/.test(name),
      'Expected show or hide and a display name',
    );
    check(db.prepare('SELECT 1 FROM domains WHERE service=?').get(arg), 'Unknown service');
    db.prepare(
      `INSERT INTO listings VALUES (?,?,?) ON CONFLICT(service) DO UPDATE SET
      name=excluded.name, visible=excluded.visible`,
    ).run(arg, name, Number(mode === 'show'));
    return;
  }
  if (cmd === 'policy') {
    const [mode] = rest;
    check(
      rest.length === 1 && ['allowed', 'protected'].includes(mode),
      'Expected allowed or protected',
    );
    const updated = db.prepare('UPDATE policies SET mode=? WHERE service=?').run(mode, arg);
    if (updated.changes) return;
    check(validHost(arg), 'Unknown service');
    check('https://' + arg !== origin, 'Reserved domain');
    if (mode === 'allowed') return; // Unregistered hosts are already public.
    // Register the host and its protected policy together, like the dashboard.
    cmd = 'create-service';
    rest = [mode, arg];
    arg = '';
  }
  if (['register', 'register-protected', 'create-service', 'add-domains'].includes(cmd)) {
    const mode =
      cmd === 'create-service'
        ? rest.shift()
        : cmd === 'register-protected'
          ? 'protected'
          : 'allowed';
    check(['allowed', 'protected'].includes(mode), 'Invalid policy');
    check(rest.length, 'Expected domains');
    rest = rest.map(normalize);
    if (cmd === 'create-service' && !arg) arg = rest[0];
    else if (cmd !== 'add-domains') {
      check(/^[a-z][a-z0-9-]{0,62}$/.test(arg ?? ''), 'Invalid service ID');
    }
    db.exec('BEGIN IMMEDIATE');
    try {
      const existing = db.prepare('SELECT mode FROM policies WHERE service=?').get(arg);
      if (cmd === 'create-service') check(!existing, 'Service ID already registered');
      if (cmd === 'add-domains') check(existing, 'Unknown service');
      // A retry or another domain must never downgrade an existing policy.
      db.prepare('INSERT OR IGNORE INTO policies(service,mode) VALUES (?,?)').run(arg, mode);
      if (cmd === 'register-protected') {
        check(
          db.prepare('SELECT mode FROM policies WHERE service=?').get(arg).mode === 'protected',
          'Protect the existing service first',
        );
      }
      for (const host of rest) {
        check(validHost(host) && 'https://' + host !== origin, 'Invalid or reserved domain');
        db.prepare('INSERT OR IGNORE INTO domains VALUES (?,?)').run(host, arg);
        check(
          db.prepare('SELECT service FROM domains WHERE host=?').get(host).service === arg,
          'Domain already registered',
        );
      }
      db.exec('COMMIT');
    } catch (error) {
      db.exec('ROLLBACK');
      throw error;
    }
    return arg;
  }
  check(email && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email), 'Expected operator email');
  if (['suspend', 'resume', 'signout'].includes(cmd)) {
    const id = user();
    check(!rest.length && id && id !== master, 'Expected a non-master operator');
    if (cmd === 'suspend') db.prepare('INSERT OR IGNORE INTO suspended VALUES (?)').run(id);
    if (cmd === 'resume') db.prepare('DELETE FROM suspended WHERE operator=?').run(id);
    if (cmd === 'signout') db.prepare('DELETE FROM session WHERE userId=?').run(id);
    return;
  }
  if (cmd === 'grant' || cmd === 'revoke') {
    const service = resolve(rest[0]);
    check(
      rest.length === 1 &&
        user() &&
        db.prepare('SELECT 1 FROM domains WHERE service=?').get(service),
      'Unknown operator or service',
    );
    db.prepare(
      cmd === 'grant'
        ? 'INSERT OR IGNORE INTO grants VALUES (?,?)'
        : 'DELETE FROM grants WHERE operator=? AND service=?',
    ).run(user(), service);
    return;
  }
  check(!rest.length, 'Unexpected arguments');
  if (cmd === 'bootstrap' || cmd === 'add') {
    if (cmd === 'bootstrap' && master) {
      check(master === user(), 'Another master already exists');
      return;
    }
    check(cmd === 'bootstrap' || master, 'Bootstrap first');
    check(!user(), 'Operator already exists');
    const secret = password();
    if (cmd === 'bootstrap') {
      // Only a server-side bootstrap may nominate a master. The insert trigger
      // records the master in the same SQLite statement as the new user.
      db.prepare("INSERT OR IGNORE INTO settings VALUES ('bootstrapEmail',?)").run(email);
      check(setting('bootstrapEmail') === email, 'Another bootstrap is pending');
    }
    let result;
    try {
      result = await auth.api.signUpEmail({ body: { email, name: email, password: secret } });
    } catch (error) {
      if (cmd === 'bootstrap' && !user()) {
        db.prepare("DELETE FROM settings WHERE key='bootstrapEmail' AND value=?").run(email);
      }
      throw error;
    }
    if (cmd === 'bootstrap')
      check(setting('master') === result.user.id, 'Another master already exists');
    return result.user.id;
  }
  check(cmd === 'reset' && user(), 'Expected reset and an existing operator');
  const hash = await hashPassword(password());
  db.exec('BEGIN IMMEDIATE');
  check(
    db
      .prepare("UPDATE account SET password=? WHERE userId=? AND providerId='credential'")
      .run(hash, user()).changes === 1,
    'Missing password account',
  );
  db.prepare('DELETE FROM passkey WHERE userId=?').run(user());
  db.prepare('DELETE FROM session WHERE userId=?').run(user());
  db.prepare('DELETE FROM attempts WHERE email=?').run(email);
  db.exec('COMMIT');
}
