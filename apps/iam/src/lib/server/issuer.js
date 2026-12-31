import { createPrivateKey, createPublicKey, generateKeyPairSync, sign } from 'node:crypto';
import { digest, random } from './store.js';

function signer({ db, setting }) {
  if (!setting('issuer')) {
    const { privateKey } = generateKeyPairSync('ed25519');
    db.prepare("INSERT OR IGNORE INTO settings VALUES ('issuer',?)").run(
      privateKey.export({ format: 'pem', type: 'pkcs8' }),
    );
  }
  return createPrivateKey(setting('issuer'));
}

function signed(privateKey, value) {
  const body = Buffer.from(JSON.stringify(value)).toString('base64url');
  return body + '.' + sign(null, Buffer.from(body), privateKey).toString('base64url');
}

export function issueAccess(app, host, ticket) {
  const expires = Math.min(Date.parse(ticket.expiresAt), Date.now() + 300_000);
  return signed(signer(app), {
    host,
    operator: ticket.userId,
    session: digest(ticket.sid),
    expires,
    nonce: random(),
  });
}

// A single synchronous read transaction prevents mixing policies and grants
// from different CLI commits. No passwords, cookie values or private keys.
export function snapshot({ db, origin, setting }) {
  const issued = Date.now();
  if (!setting('master')) return null;
  const privateKey = signer({ db, setting });
  const key = createPublicKey(privateKey).export({ format: 'jwk' }).x;
  db.exec('BEGIN');
  try {
    const hosts = new Map();
    for (const { host, mode, operator } of db
      .prepare(
        `SELECT host,mode,operator FROM domains LEFT JOIN policies USING(service)
       LEFT JOIN grants USING(service) ORDER BY host,operator`,
      )
      .all()) {
      if (mode === 'allowed') continue;
      if (mode !== 'protected') throw Error('Missing service policy');
      if (!hosts.has(host)) hosts.set(host, []);
      if (operator) hosts.get(host).push(operator);
    }
    const sessions = db
      .prepare(
        'SELECT id FROM session WHERE expiresAt>? AND userId NOT IN (SELECT operator FROM suspended)',
      )
      .all(new Date(issued).toISOString())
      .map(({ id }) => digest(id));
    // After the initial five-minute signature, renew the opaque handle only
    // inside this 30-second signed snapshot, never beyond session expiry.
    const renewed = Object.fromEntries(
      db
        .prepare(
          'SELECT a.key, s.expiresAt FROM access a JOIN session s ON a.sid=s.id WHERE s.expiresAt>?',
        )
        .all(new Date(issued).toISOString())
        .map((r) => [r.key, Date.parse(r.expiresAt)]),
    );
    const credentials = db
      .prepare(
        'SELECT userId,credentialID,publicKey,counter,transports FROM passkey WHERE userId NOT IN (SELECT operator FROM suspended)',
      )
      .all();
    return {
      key,
      policy: signed(privateKey, {
        origin,
        issued,
        expires: issued + 30_000,
        protected: Object.fromEntries(hosts),
        sessions,
        renewed,
        credentials,
      }),
    };
  } finally {
    db.exec('ROLLBACK');
  }
}
