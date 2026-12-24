import { error } from '@sveltejs/kit';
import { store } from '#lib/server/store.js';

export async function POST({ request }) {
  const { auth, db, origin } = await store();
  if (request.headers.get('origin') !== origin) error(403);
  const form = await request.formData();
  const email = String(form.get('email')).trim().toLowerCase();
  const password = String(form.get('password'));
  if (email.length > 254 || password.length > 128) error(400);
  const target = new URL(origin);
  const id = form.get('request');
  if (id) target.searchParams.set('request', String(id));
  db.prepare('DELETE FROM attempts WHERE until<=?').run(Date.now());
  const row = db
    .prepare(
      `INSERT INTO attempts VALUES (?,1,?)
    ON CONFLICT(email) DO UPDATE SET count=count+1 RETURNING count`,
    )
    .get(email, Date.now() + 60000);
  if (row.count > 5) error(429, 'Too many attempts. Try again in a minute.');
  const result = await auth.api.signInEmail({ body: { email, password }, asResponse: true });
  const suspended = db
    .prepare('SELECT 1 FROM suspended JOIN user ON operator=user.id WHERE email=?')
    .get(email);
  if (!result.ok || suspended) target.searchParams.set('failed', '1');
  else db.prepare('DELETE FROM attempts WHERE email=?').run(email);
  const headers = new Headers({ location: target.href, 'cache-control': 'no-store' });
  if (result.ok && !suspended) {
    for (const cookie of result.headers.getSetCookie()) headers.append('set-cookie', cookie);
  }
  return new Response(null, { status: 303, headers });
}
