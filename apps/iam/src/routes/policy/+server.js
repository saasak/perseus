import { error, json } from '@sveltejs/kit';
import { store } from '#lib/server/store.js';
import { snapshot } from '#lib/server/issuer.js';

// Internal only. Caddy's IAM site uses an explicit allowlist.
export async function GET() {
  const policy = snapshot(await store());
  if (!policy) error(503);
  return json(policy);
}
