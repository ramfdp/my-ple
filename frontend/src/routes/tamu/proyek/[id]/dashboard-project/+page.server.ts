import { env } from '$env/dynamic/private';
import type { Entry } from '$lib/finance-dashboard';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ params, cookies, setHeaders }) => {
  setHeaders({ 'cache-control': 'private, no-store' });
  const name = `myhis_guest_${params.id}`;
  const token = cookies.get(name);
  if (!token || !/^[1-9]\d*$/.test(params.id)) return { entries: undefined as Entry[] | undefined };
  const response = await fetch(new URL(`/guest/projects/${params.id}/entries`, env.FINANCE_AUTH_ORIGIN || 'http://localhost:3000'), {
    headers: { cookie: `${name}=${encodeURIComponent(token)}` }, cache: 'no-store',
    redirect: 'error', signal: AbortSignal.timeout(5000)
  }).catch(() => undefined);
  if (!response?.ok) return { entries: undefined as Entry[] | undefined };
  const data: { entries?: Entry[] } = await response.json().catch(() => ({}));
  return { entries: data.entries };
};
