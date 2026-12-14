import { env } from '$env/dynamic/private';
import { error, redirect } from '@sveltejs/kit';
import type { LayoutServerLoad } from './$types';
import type { FinanceProject } from '$lib/finance-projects';

export const load: LayoutServerLoad = async ({ params, cookies, url, setHeaders }) => {
  setHeaders({ 'cache-control': 'private, no-store' });
  const home = `/tamu/proyek/${params.id}`;
  if (url.pathname.replace(/\/$/, '') === home + '/masuk') return { project: null };
  if (!/^[1-9]\d*$/.test(params.id)) error(404, 'Proyek tidak ditemukan.');
  const name = `myhis_guest_${params.id}`;
  const token = cookies.get(name);
  if (!token) redirect(303, home + '/masuk');
  const response = await fetch(new URL(`/guest/projects/${params.id}`, env.FINANCE_AUTH_ORIGIN || 'http://localhost:3000'), {
    headers: { cookie: `${name}=${encodeURIComponent(token)}` }, cache: 'no-store',
    redirect: 'error', signal: AbortSignal.timeout(5000)
  }).catch(() => error(503, 'Layanan akses proyek tidak tersedia.'));
  if (response.status === 401) redirect(303, home + '/masuk');
  if (!response.ok) error(503, 'Proyek tidak dapat dimuat.');
  const { project, guest_name, pic_code }: { project: FinanceProject; guest_name?: string; pic_code?: string | null } = await response.json();
  return { project, guestName: guest_name?.trim(), picCode: pic_code ?? '' };
};