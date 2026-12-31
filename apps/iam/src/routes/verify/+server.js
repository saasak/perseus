import { issueAccess } from '#lib/server/issuer.js';
import { isIP } from 'node:net';
import { store, digest, random, validHost } from '#lib/server/store.js';

const reply = (status, headers = {}) =>
  new Response(null, {
    status,
    headers: {
      'cache-control': 'no-store',
      'referrer-policy': 'no-referrer',
      ...headers,
    },
  });
const cookie = (key, value, age) =>
  '__Host-pk-' + key + '=' + value + '; Path=/; Secure; HttpOnly; SameSite=Lax; Max-Age=' + age;

export async function GET({ request, cookies }) {
  const app = await store();
  const { db, origin, policy, allowed } = app;
  const host = request.headers.get('x-pk-host')?.toLowerCase().replace(/\.$/, '');
  const globalIngress = request.headers.get('x-pk-ingress') === 'global';
  // uncloud probes each machine by IP before adding it to DNS.
  if (
    globalIngress &&
    host &&
    isIP(host) &&
    request.headers.get('x-forwarded-uri') === '/.uncloud-verify'
  )
    return reply(204);
  if (!validHost(host)) return reply(403);
  if (!app.setting('master')) return reply(503);
  const mode = policy(host);
  // Only the global gate runs before Caddy has selected an application.
  // Caddy still determines whether the hostname has a route.
  if (globalIngress && mode === undefined) return reply(204);
  if (!mode) return reply(403);
  const uri = request.headers.get('x-forwarded-uri') ?? '/';
  const method = request.headers.get('x-forwarded-method');

  const rootCallback = uri.startsWith('/?__pk_code=');
  const callback = rootCallback || uri.startsWith('/_pk/callback?');
  if (mode === 'allowed') {
    // Drop a stale login code if the service became public during sign-in.
    return callback ? reply(303, { location: '/' }) : reply(204);
  }
  if (mode !== 'protected') return reply(403);
  const now = Date.now();
  if (callback) {
    if (method !== 'GET') return reply(403);
    const code = new URL(uri, origin).searchParams.get(rootCallback ? '__pk_code' : 'code');
    const proof = cookies.get('__Host-pk-proof');
    if (!code || !proof) return reply(403);
    const ticket = db
      .prepare(
        `SELECT c.id,t.sid,s.userId,s.expiresAt FROM tickets t
      JOIN challenges c ON c.id=t.challenge JOIN session s ON s.id=t.sid
      WHERE t.code=? AND c.proof=? AND c.host=? AND c.expires>? AND s.expiresAt>?`,
      )
      .get(digest(code), digest(proof), host, now, new Date(now).toISOString());
    if (!ticket || !allowed(ticket.userId, host)) return reply(403);
    if (!db.prepare('DELETE FROM challenges WHERE id=?').run(ticket.id).changes) return reply(403);
    const token = issueAccess(app, host, ticket);
    db.prepare('INSERT INTO access VALUES (?,?,?)').run(digest(token), host, ticket.sid);
    return reply(303, { location: '/', 'set-cookie': cookie('access', token, 28800) });
  }
  const token = cookies.get('__Host-pk-access');
  const session =
    token &&
    db
      .prepare(
        `SELECT s.userId FROM access a JOIN session s ON s.id=a.sid
    WHERE a.key=? AND a.host=? AND s.expiresAt>?`,
      )
      .get(digest(token), host, new Date(now).toISOString());
  if (session)
    return allowed(session.userId, host)
      ? reply(204, { 'x-perseus-operator': session.userId })
      : reply(403);
  if (method !== 'GET' || !request.headers.get('accept')?.includes('text/html')) return reply(401);
  const id = random(),
    proof = random();
  db.prepare('DELETE FROM challenges WHERE expires<=?').run(now);
  db.prepare('INSERT INTO challenges VALUES (?,?,?,?)').run(id, host, digest(proof), now + 300000);
  return reply(303, {
    location: origin + '/?request=' + id,
    'set-cookie': cookie('proof', proof, 300),
  });
}
