import { error, json } from '@sveltejs/kit';
import { store } from '#lib/server/store.js';

// Expose only the WebAuthn ceremonies. Better Auth's general API includes signup.
export async function POST({ request }) {
  const { auth, origin, db } = await store();
  if (
    request.headers.get('origin') !== origin ||
    request.headers.get('content-type') !== 'application/json'
  )
    error(403);
  const { action, response, id } = (await request.json().catch(() => error(400))) ?? {};
  const headers = request.headers;
  const params = { headers, asResponse: true };
  let result;
  switch (action) {
    case 'register':
      result = await auth.api.generatePasskeyRegistrationOptions({ ...params, query: {} });
      break;
    case 'login':
      result = await auth.api.generatePasskeyAuthenticationOptions(params);
      break;
    case 'enroll':
      result = await auth.api.verifyPasskeyRegistration({ ...params, body: { response } });
      break;
    case 'authenticate':
      result = await auth.api.verifyPasskeyAuthentication({ ...params, body: { response } });
      if (result.ok) {
        const { session } = await result.json();
        if (!db.prepare('SELECT 1 FROM session WHERE id=?').get(session.id)) error(403);
      }
      break;
    case 'remove': {
      const session = await auth.api.getSession({ headers });
      if (!session || typeof id !== 'string') error(403);
      if (
        !db.prepare('DELETE FROM passkey WHERE userId=? AND id=?').run(session.user.id, id).changes
      )
        error(404);
      db.prepare('DELETE FROM session WHERE userId=? AND id<>?').run(
        session.user.id,
        session.session.id,
      );
      return json({ ok: true });
    }
    default:
      error(400);
  }
  if (!result.ok) error(result.status >= 400 ? result.status : 400);
  // Do not return session tokens or credential records to browser JavaScript.
  const out = json(['login', 'register'].includes(action) ? await result.json() : { ok: true });
  for (const cookie of result.headers.getSetCookie()) out.headers.append('set-cookie', cookie);
  return out;
}
