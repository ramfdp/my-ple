import { env } from '$env/dynamic/private';
import { error, redirect } from '@sveltejs/kit';
import { canUseFinance } from '$lib/finance-access';
import type { LayoutServerLoad } from './$types';

export const load: LayoutServerLoad = async ({ cookies, setHeaders, url }) => {
  // Re-check the current role on navigation within the Finance layout.
  void url.pathname;
  setHeaders({ 'cache-control': 'private, no-store' });
  const token = cookies.get('my_ple_session');
  if (!token) redirect(303, '/');

  let response: Response;
  try {
    response = await fetch(new URL('/auth/me', env.FINANCE_AUTH_ORIGIN || 'http://localhost:3000'), {
      headers: { cookie: `my_ple_session=${encodeURIComponent(token)}` },
      cache: 'no-store',
      redirect: 'error',
      signal: AbortSignal.timeout(5000)
    });
  } catch {
    error(503, 'Layanan autentikasi tidak tersedia.');
  }
  if (response.status === 401) redirect(303, '/');
  if (!response.ok) error(503, 'Layanan autentikasi tidak tersedia.');

  const profile = await response.json().catch(() => null);
  if (!canUseFinance(profile?.user?.role)) error(403, 'Finance App hanya untuk admin dan tim keuangan.');
  return {};
};
