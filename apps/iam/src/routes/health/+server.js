import { store } from '#lib/server/store.js';
export async function GET() {
  const { db } = await store();
  db.prepare('SELECT 1 FROM grants LIMIT 1').get();
  return new Response(null, { status: 204 });
}
