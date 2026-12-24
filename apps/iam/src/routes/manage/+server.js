import { error, redirect, json } from '@sveltejs/kit';
import { administer } from '#lib/server/admin.js';
import { store } from '#lib/server/store.js';

export async function GET({ request }) {
  const { auth, apps } = await store();
  const session = await auth.api.getSession({ headers: request.headers });
  if (!session) error(401);
  return json({ apps: apps(session.user.id) });
}

export async function POST({ request }) {
  const { auth, setting, origin } = await store();
  if (request.headers.get('origin') !== origin) error(403);
  const session = await auth.api.getSession({ headers: request.headers });
  if (!session || session.user.id !== setting('master')) error(403);
  const api = request.headers.get('content-type')?.split(';')[0] === 'application/json';
  let form;
  try {
    form = api ? new Map(Object.entries(await request.json())) : await request.formData();
  } catch {
    error(400);
  }
  const field = (key) => String(form.get(key) ?? '').trim();
  const cmd = field('action');
  let args;
  switch (cmd) {
    case 'add':
      args = [cmd, field('email')];
      break;
    case 'listing':
      args = [cmd, field('service'), field('mode'), field('name')];
      break;
    case 'policy':
      args = [cmd, field('service'), field('mode')];
      break;
    case 'register':
      if (form.has('mode') && !['allowed', 'protected'].includes(field('mode'))) error(400);
      args = [
        field('mode') === 'protected' ? 'register-protected' : cmd,
        field('service'),
        ...field('domains').split(/\s+/),
      ];
      break;
    case 'grant':
    case 'revoke':
      args = [cmd, field('email'), field('service')];
      break;
    default:
      error(400);
  }
  try {
    await administer(args, () => form.get('password'));
  } catch {
    if (api) return json({ error: 'Invalid or conflicting values' }, { status: 400 });
    redirect(303, '/?notice=invalid');
  }
  if (api) return json({ ok: true });
  redirect(303, '/?notice=saved');
}
