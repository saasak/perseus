import { DatabaseSync } from 'node:sqlite';
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createServer } from 'node:http';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { randomUUID } from 'node:crypto';

test('bootstrap, browser exchange, isolation, revocation and recovery', async (t) => {
  const temp = mkdtempSync(join(tmpdir(), 'pk-test-'));
  t.after(() => rmSync(temp, { recursive: true }));
  const origin = 'https://iam.perseus.test';
  process.env.ORIGIN = origin;
  process.env.PK_DATABASE = join(temp, 'iam.sqlite');
  const admin = (args, input = '', status = 0) => {
    const result = spawnSync(process.execPath, ['admin.js', ...args.split(' ')], {
      input,
      encoding: 'utf8',
    });
    assert.equal(result.status, status, result.stderr);
  };
  const email = 'admin@example.test',
    password = randomUUID();
  admin('bootstrap ' + email, password);
  admin('bootstrap ' + email, randomUUID());
  admin('bootstrap other@example.test', randomUUID(), 1);
  admin('register demo demo.perseus.test other.perseus.test');
  admin('register-protected second second.perseus.test');
  admin('register second demo.perseus.test', '', 1);
  // Simulate a pre-policy volume. Existing services must not become public.
  const legacy = new DatabaseSync(process.env.PK_DATABASE);
  legacy.exec('DROP TABLE policies');
  legacy.close();
  const { handler } = await import('../build/handler.js');
  const server = createServer(handler);
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  t.after(() => server.close());
  const request = (path, headers = {}, body) =>
    fetch('http://127.0.0.1:' + server.address().port + path, {
      headers,
      body,
      method: body ? 'POST' : 'GET',
      redirect: 'manual',
    });
  const login = (pass) =>
    request('/login', { origin }, new URLSearchParams({ email, password: pass }));
  const cookie = (r) => r.headers.get('set-cookie').split(';')[0];
  const location = (r) => r.headers.get('location');
  const verify = (host, token = '', uri = '/') =>
    request('/verify', {
      'x-pk-host': host + '.perseus.test',
      'x-forwarded-uri': uri,
      'x-forwarded-method': 'GET',
      accept: 'text/html',
      cookie: token,
      'x-perseus-operator': 'forged',
    });
  assert.equal((await request('/api/auth/sign-up/email')).status, 404);
  assert.equal(
    (
      await request(
        '/login',
        { origin: 'https://evil.test' },
        new URLSearchParams({ email, password }),
      )
    ).status,
    403,
  );
  assert.equal((await verify('unknown')).status, 403);
  assert.equal((await request('/verify', { 'x-pk-host': 'demo.perseus.test' })).status, 401);
  const globalCheck = (host, uri = '/') =>
    request('/verify', { 'x-pk-host': host, 'x-pk-ingress': 'global', 'x-forwarded-uri': uri });
  assert.equal((await globalCheck('new.perseus.test')).status, 204);
  assert.equal((await globalCheck('DEMO.perseus.test.')).status, 401);
  assert.equal((await globalCheck('demo.perseus.test', '/.uncloud-verify')).status, 401);
  assert.equal((await globalCheck('192.0.2.1', '/.uncloud-verify')).status, 204);
  assert.equal((await globalCheck('192.0.2.1')).status, 403);
  assert.equal((await globalCheck('')).status, 403);
  const start = await verify('demo');
  assert.equal(start.status, 303);
  const proof = cookie(start);
  const prompt = location(start).slice(origin.length);
  const page = await request(prompt);
  assert.equal(page.headers.get('referrer-policy'), 'same-origin');
  const html = await page.text();
  assert.match(html, /Operator sign in/);
  assert.doesNotMatch(html, /<meta[^>]+name=["']?referrer/i);
  const opaque = await request(
    '/login',
    { origin: 'null' },
    new URLSearchParams({ email, password }),
  );
  assert.equal(opaque.status, 403);
  const signed = await login(password);
  assert.equal(signed.status, 303);
  assert.match(signed.headers.get('set-cookie'), /__Host-perseus.*Secure/i);
  const iam = cookie(signed);
  const passkey = (action, cookie = '', from = origin) =>
    request(
      '/passkey',
      { origin: from, cookie, 'content-type': 'application/json' },
      JSON.stringify({ action }),
    );
  assert.equal((await passkey('register')).status, 401);
  assert.equal((await passkey('register', iam, 'https://evil.test')).status, 403);
  assert.equal((await passkey('signup', iam)).status, 400);
  const passkeyOptions = await (await passkey('register', iam)).json();
  assert.equal(passkeyOptions.rp.id, 'iam.perseus.test');
  assert.equal(passkeyOptions.authenticatorSelection.userVerification, 'required');
  assert.equal((await (await passkey('login')).json()).userVerification, 'required');
  const resume = (path) => request(path, { cookie: iam });
  assert.equal((await resume(prompt)).status, 403);
  const manage = (cookie, action, fields) =>
    request('/manage', { cookie, origin }, new URLSearchParams({ action, ...fields }));
  assert.match(await (await resume('/')).text(), /Access control/);
  const credentials = { email: 'other@example.test', password: randomUUID() };
  assert.equal(location(await manage(iam, 'add', credentials)), '/?notice=saved');
  const other = cookie(await request('/login', { origin }, new URLSearchParams(credentials)));
  assert.doesNotMatch(await (await request('/', { cookie: other })).text(), /Access control/);
  assert.equal(
    (await manage(other, 'grant', { email: credentials.email, service: 'demo' })).status,
    403,
  );
  assert.equal((await manage(iam, 'reset', credentials)).status, 400);
  assert.equal(
    location(
      await manage(iam, 'register', {
        service: 'third',
        domains: 'third.example.test demo.perseus.test',
      }),
    ),
    '/?notice=invalid',
  );
  assert.doesNotMatch(await (await resume('/')).text(), /third.example.test/);
  assert.equal(location(await manage(iam, 'grant', { email, service: 'demo' })), '/?notice=saved');
  const list = async (cookie) => (await (await request('/manage', { cookie })).json()).apps;
  const update = (cookie, body, site = origin) =>
    request(
      '/manage',
      {
        cookie,
        origin: site,
        'content-type': 'application/json',
      },
      JSON.stringify(body),
    );
  const policy = { action: 'policy', service: 'demo', mode: 'allowed' };
  assert.equal((await update(other, policy)).status, 403);
  assert.equal((await update(iam, { ...policy, mode: 'typo' })).status, 400);
  assert.equal((await update(iam, policy)).status, 200);
  assert.equal((await verify('demo')).status, 204);
  assert.equal((await verify('other')).status, 204);
  assert.equal((await list(other)).length, 2);
  assert.equal(
    location(await manage(iam, 'policy', { service: 'demo', mode: 'protected' })),
    '/?notice=saved',
  );
  assert.equal((await verify('other')).status, 303);
  admin('register demo demo.perseus.test');
  assert.equal((await verify('demo')).status, 303);
  const listing = { action: 'listing', service: 'demo', mode: 'show', name: 'Demo Studio' };
  assert.equal((await request('/manage')).status, 401);
  assert.deepEqual(await list(other), []);
  assert.equal((await update(other, listing)).status, 403);
  assert.equal((await update(iam, listing, 'https://evil.test')).status, 403);
  assert.equal((await update(iam, { ...listing, service: 'unknown' })).status, 400);
  assert.equal((await update(iam, listing)).status, 200);
  assert.deepEqual(
    (await list(iam)).map((app) => app.host),
    ['demo.perseus.test', 'other.perseus.test'],
  );
  assert.match(await (await resume('/')).text(), /href="https:\/\/demo.perseus.test\/"/);
  assert.equal(
    (await update(iam, { action: 'grant', email: credentials.email, service: 'demo' })).status,
    200,
  );
  assert.equal((await list(other))[0].name, 'Demo Studio');
  assert.equal(
    (await update(iam, { action: 'revoke', email: credentials.email, service: 'demo' })).status,
    200,
  );
  assert.deepEqual(await list(other), []);
  admin('listing demo hide Demo');
  assert.deepEqual(await list(iam), []);
  const second = await verify('second');
  assert.equal((await resume(location(second).slice(origin.length))).status, 403);
  const callback = await resume(prompt);
  assert.equal(callback.status, 303);
  const target = new URL(location(callback));
  assert.equal(target.pathname, '/');
  assert.ok(target.searchParams.has('__pk_code'));
  assert.equal(target.host, 'demo.perseus.test');
  const uri = target.pathname + target.search;
  assert.equal((await verify('demo', '', uri)).status, 403);
  assert.equal((await verify('other', proof, uri)).status, 403);
  const exchange = await verify('demo', proof, uri);
  assert.equal(exchange.status, 303);
  assert.equal((await verify('demo', proof, uri)).status, 403);
  const token = cookie(exchange);
  const access = await verify('demo', token);
  assert.equal(access.status, 204); // A hidden launcher entry does not revoke a grant.
  assert.equal(location(await manage(iam, 'listing', listing)), '/?notice=saved');
  assert.equal((await list(iam))[0].name, 'Demo Studio');
  assert.ok(access.headers.get('x-perseus-operator'));
  assert.notEqual(access.headers.get('x-perseus-operator'), 'forged');
  assert.equal((await verify('other', token)).status, 303);
  assert.equal(location(await manage(iam, 'revoke', { email, service: 'demo' })), '/?notice=saved');
  assert.equal((await verify('demo', token)).status, 403);
  admin('grant ' + email + ' demo');
  const next = randomUUID();
  admin('reset ' + email, next);
  assert.equal((await verify('demo', token)).status, 303);
  assert.match(location(await login(password)), /failed/);
  admin('register docs docs.perseus.test');
  const publicAccess = await verify('docs', '__Host-pk-access=invalid', '/api');
  assert.equal(publicAccess.status, 204);
  assert.equal(publicAccess.headers.get('x-perseus-operator'), null);
  assert.equal(publicAccess.headers.get('set-cookie'), null);
  admin('policy docs protected');
  assert.equal((await verify('docs')).status, 303);
  admin('policy docs allowed');
  assert.equal((await verify('docs')).status, 204);
  const fresh = cookie(await login(next));
  const registration = {
    action: 'create-service',
    service: 'reports',
    domains: 'Reports.perseus.test, charts.perseus.test',
  };
  assert.equal((await update(other, registration)).status, 403);
  assert.equal((await update(fresh, registration)).status, 200);
  assert.equal((await verify('charts')).status, 204);
  assert.equal((await update(fresh, { ...registration, domains: 'new.example.test' })).status, 400);
  assert.equal(
    (await update(fresh, { ...registration, service: 'reserved', domains: 'iam.perseus.test' }))
      .status,
    400,
  );
  const alias = { action: 'add-domains', service: 'second', domains: 'alias.perseus.test' };
  assert.equal((await update(fresh, { ...alias, service: 'missing' })).status, 400);
  assert.equal((await update(fresh, alias)).status, 200);
  assert.equal((await verify('alias')).status, 303);
  const dashboard = (cookie, query) => request('/?view=' + query, { cookie }).then((r) => r.text());
  const services = await dashboard(fresh, 'services');
  assert.match(services, /Register service/);
  assert.doesNotMatch(services, /<(details|summary)\b/);
  assert.match(await dashboard(fresh, 'services&item=second'), /Change to Allowed/);
  assert.doesNotMatch(await dashboard(other, 'operators'), /Add operator|Access control/);
  const added = await manage(fresh, 'create-service', {
    view: 'services',
    task: 'new',
    service: 'studio',
    mode: 'protected',
    domains: 'studio.perseus.test',
  });
  assert.equal(location(added), '/?notice=saved&view=services&item=studio');
  assert.equal((await verify('studio')).status, 303);
  const operator = credentials.email;
  const suspend = { action: 'suspend', email: operator };
  assert.equal((await update(other, suspend)).status, 403);
  assert.equal((await update(fresh, suspend, 'https://evil.test')).status, 403);
  for (const action of ['suspend', 'signout', 'resume']) {
    assert.equal((await update(fresh, { action, email })).status, 400);
  }
  assert.equal(
    (await update(fresh, { action: 'grant', email: operator, service: 'second' })).status,
    200,
  );
  const challenge = await verify('second');
  const approval = await request(location(challenge).slice(origin.length), { cookie: other });
  const ticket = new URL(location(approval));
  const bearer = cookie(await verify('second', cookie(challenge), ticket.pathname + ticket.search));
  assert.equal((await verify('second', bearer)).status, 204);
  const operatorLogin = () => request('/login', { origin }, new URLSearchParams(credentials));
  const another = cookie(await operatorLogin());
  assert.equal((await update(fresh, suspend)).status, 200);
  for (const token of [other, another]) {
    assert.equal((await request('/manage', { cookie: token })).status, 401);
  }
  assert.equal((await verify('second', bearer)).status, 303);
  assert.match(await dashboard(fresh, 'operators'), /Suspended/);
  const blocked = await operatorLogin();
  assert.match(location(blocked), /failed/);
  assert.equal(blocked.headers.get('set-cookie'), null);
  assert.equal((await update(fresh, { action: 'resume', email: operator })).status, 200);
  assert.equal((await request('/manage', { cookie: other })).status, 401);
  const restored = cookie(await operatorLogin());
  assert.ok((await list(restored)).some((app) => app.service === 'second'));
  assert.equal((await update(fresh, { action: 'signout', email: operator })).status, 200);
  assert.equal((await request('/manage', { cookie: restored })).status, 401);
  assert.ok(cookie(await operatorLogin()));

  const host = 'stats.perseus.test';
  admin('policy STATS.perseus.test. protected');
  admin('policy ' + host + ' protected');
  assert.equal((await globalCheck(host)).status, 401);
  assert.ok(!(await list(fresh)).some((app) => app.service === host));
  admin('grant ' + email + ' ' + host);
  assert.ok((await list(fresh)).some((app) => app.service === host));
  assert.equal(
    (await update(fresh, { ...alias, service: host, domains: 'stats.example.test' })).status,
    200,
  );
  admin('policy stats.example.test allowed');
  assert.equal((await globalCheck(host)).status, 204);
  admin('policy ' + host + ' protected');
  assert.equal((await globalCheck('stats.example.test')).status, 401);
  assert.ok((await list(fresh)).some((app) => app.service === host));
  admin('revoke ' + email + ' stats.example.test');
  assert.ok(!(await list(fresh)).some((app) => app.service === host));
  admin('policy alias.perseus.test allowed');
  assert.equal((await globalCheck('second.perseus.test')).status, 204);
  for (const invalid of [
    'missing',
    'iam.perseus.test',
    'https://stats.perseus.test',
    '*.example.test',
  ]) {
    admin('policy ' + invalid + ' protected', '', 1);
  }
  const unnamed = await manage(fresh, 'create-service', {
    view: 'services',
    domains: 'graphs.example.test',
    mode: 'protected',
  });
  assert.equal(location(unnamed), '/?notice=saved&view=services&item=graphs.example.test');
  assert.equal((await globalCheck('graphs.example.test')).status, 401);
  assert.equal(
    (await request('/logout', { origin, cookie: fresh }, new URLSearchParams())).status,
    303,
  );
  assert.equal((await request(prompt, { cookie: fresh })).status, 400);
  assert.match(await (await request('/', { cookie: fresh })).text(), /Operator sign in/);
});
