export async function handle({ event, resolve }) {
  const response = await resolve(event);
  // Never cache redirects, access decisions, or operator data at the ingress.
  if (!event.url.pathname.startsWith('/_app/')) {
    response.headers.set('cache-control', 'no-store');
    // A no-referrer document sends Origin: null on native form POSTs.
    const policy = event.url.pathname === '/' ? 'same-origin' : 'no-referrer';
    response.headers.set('referrer-policy', policy);
  }
  return response;
}
