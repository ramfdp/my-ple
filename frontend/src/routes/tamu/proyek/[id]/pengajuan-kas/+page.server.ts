import { env } from '$env/dynamic/private';
import type { CashRequest } from '$lib/cash-requests';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ params, cookies, setHeaders }) => {
  setHeaders({ 'cache-control': 'private, no-store' });
  const name = `myhis_guest_${params.id}`;
  const token = cookies.get(name);
  if (!token || !/^[1-9]\d*$/.test(params.id)) return { requests: undefined as CashRequest[] | undefined };
  const response = await fetch(new URL(`/guest/projects/${params.id}/cash-requests?projectId=${params.id}`, env.FINANCE_AUTH_ORIGIN || 'http://localhost:3000'), {
    headers: { cookie: `${name}=${encodeURIComponent(token)}` }, cache: 'no-store',
    redirect: 'error', signal: AbortSignal.timeout(5000)
  }).catch(() => undefined);
  if (!response?.ok) return { requests: undefined as CashRequest[] | undefined };
  const data: { requests?: CashRequest[] } = await response.json().catch(() => ({}));
  return { requests: data.requests };
};
