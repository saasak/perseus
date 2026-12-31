import { withState } from '#lib/server/cluster.js';
export async function handle({ event, resolve }) {
  // Finish receiving the adapter's size-limited request before taking the
  // cluster lease. Otherwise a slow client can stall every other IAM request.
  if (process.env.PK_STATE_SOCKET && event.request.body) {
    try {
      const bytes = await event.request.arrayBuffer();
      if (bytes.byteLength > 16384) return new Response(null, { status: 413 });
      event.request = new Request(event.request, { body: bytes });
    } catch {
      return new Response(null, { status: 400 });
    }
  }
  let response;
  try {
    response = await withState(() => resolve(event), { probe: event.url.pathname === '/health' });
  } catch {
    return new Response('IAM unavailable', {
      status: 503,
      headers: { 'cache-control': 'no-store' },
    });
  }
  // Never cache redirects, access decisions, or operator data at the ingress.
  if (!event.url.pathname.startsWith('/_app/')) {
    response.headers.set('cache-control', 'no-store');
    // A no-referrer document sends Origin: null on native form POSTs.
    const policy = event.url.pathname === '/' ? 'same-origin' : 'no-referrer';
    response.headers.set('referrer-policy', policy);
  }
  return response;
}
