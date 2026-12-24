import { error } from '@sveltejs/kit';
import { store } from '#lib/server/store.js';

export async function POST({ request }) {
  const { auth, origin } = await store();
  if (request.headers.get('origin') !== origin) error(403);
  const result = await auth.api.signOut({ headers: request.headers, asResponse: true });
  if (!result.ok) error(503);
  const headers = new Headers({ location: '/', 'cache-control': 'no-store' });
  for (const cookie of result.headers.getSetCookie()) headers.append('set-cookie', cookie);
  return new Response(null, { status: 303, headers });
}
