import { env } from '$env/dynamic/private';
import { PUBLIC_CASH_FORM } from '$lib/cash-requests';
import type { User } from '$lib/api';
import type { LayoutServerLoad } from './$types';

export const load: LayoutServerLoad = async ({ cookies, url }) => {
	if (url.pathname === PUBLIC_CASH_FORM || url.pathname.startsWith('/tamu/proyek/')) {
		return { initialUser: null as User | null, sessionChecked: false };
	}
	const token = cookies.get('my_ple_session');
	if (!token) {
		return { initialUser: null as User | null, sessionChecked: true };
	}
	try {
		const response = await fetch(new URL('/auth/me', env.FINANCE_AUTH_ORIGIN || 'http://localhost:3000'), {
			headers: { cookie: `my_ple_session=${encodeURIComponent(token)}` },
			cache: 'no-store',
			redirect: 'error',
			signal: AbortSignal.timeout(3000)
		});
		if (response.status === 401) {
			return { initialUser: null as User | null, sessionChecked: true };
		}
		if (!response.ok) {
			return { initialUser: null as User | null, sessionChecked: false };
		}
		const profile = await response.json().catch(() => null);
		return { initialUser: (profile?.user ?? null) as User | null, sessionChecked: true };
	} catch {
		return { initialUser: null as User | null, sessionChecked: false };
	}
};
