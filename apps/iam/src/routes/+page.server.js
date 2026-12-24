import { error, redirect } from '@sveltejs/kit';
import { store, digest, random } from '#lib/server/store.js';

export const load = async ({ request, url }) => {
  const { db, auth, allowed, policy, setting, apps, directory } = await store();
  const id = url.searchParams.get('request');
  const challenge =
    id && db.prepare('SELECT host FROM challenges WHERE id=? AND expires>?').get(id, Date.now());
  const session = await auth.api.getSession({ headers: request.headers });
  if (id && !challenge) error(400, 'Login request expired. Reopen the service.');
  if (challenge && policy(challenge.host) === 'allowed') {
    const target = 'https://' + challenge.host;
    redirect(303, target + '/', { external: [target] });
  }
  if (challenge && session) {
    if (!allowed(session.user.id, challenge.host))
      error(403, 'Access has not been granted for this service.');
    const code = random();
    db.prepare('INSERT INTO tickets VALUES (?,?,?)').run(digest(code), id, session.session.id);
    // Existing offline workers can treat non-root navigations as cached assets.
    redirect(303, 'https://' + challenge.host + '/?__pk_code=' + code, {
      external: ['https://' + challenge.host],
    });
  }
  const admin =
    session && session.user.id === setting('master')
      ? {
          operators: db.prepare('SELECT email FROM user ORDER BY email').all(),
          domains: directory(),
          grants: db
            .prepare(
              'SELECT email,service FROM grants JOIN user ON operator=user.id ORDER BY email,service',
            )
            .all(),
        }
      : null;
  return {
    apps: session ? apps(session.user.id) : [],
    admin,
    notice: url.searchParams.get('notice'),
    email: session?.user.email,
    host: challenge?.host,
    id,
    failed: url.searchParams.has('failed'),
  };
};
