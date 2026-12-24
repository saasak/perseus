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
    case 'suspend':
    case 'resume':
    case 'signout':
    case 'add':
      args = [cmd, field('email')];
      break;
    case 'listing':
      args = [cmd, field('service'), field('mode'), field('name')];
      break;
    case 'policy':
      args = [cmd, field('service'), field('mode')];
      break;
    case 'create-service':
    case 'add-domains': {
      const hosts = field('domains')
        .toLowerCase()
        .split(/[\s,]+/)
        .filter(Boolean);
      args = [
        cmd,
        field('service'),
        ...(cmd === 'create-service' ? [field('mode') || 'allowed'] : []),
        ...hosts,
      ];
      break;
    }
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
  const view = field('view');
  let item = field('item');
  const destination = (notice, retry = false) => {
    const params = new URLSearchParams({ notice });
    if (['services', 'operators'].includes(view)) {
      params.set('view', view);
      if (item) params.set('item', item);
      if (retry && field('task')) params.set('task', field('task'));
    }
    return '/?' + params;
  };
  try {
    const created = await administer(args, () => form.get('password'));
    if (cmd === 'add') item = created;
    if (cmd === 'create-service') item = field('service');
  } catch {
    if (api) return json({ error: 'Invalid or conflicting values' }, { status: 400 });
    const issue = ['add', 'create-service', 'add-domains'].includes(cmd) ? cmd : 'invalid';
    redirect(303, destination(view ? issue : 'invalid', true));
  }
  if (api) return json({ ok: true });
  redirect(303, destination('saved'));
}
