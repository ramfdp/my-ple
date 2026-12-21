<script lang="ts">
 import { t as translate } from '$lib/i18n';
	import { restoreLanguage } from '$lib/i18n';
 import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { goBack } from '$lib/navigation';
	import { onMount } from 'svelte';
	import { api, currentUser, setAuthenticated, type User } from '$lib/api';
	import Sidebar from '$lib/components/Sidebar.svelte';
	import { startNotifications } from '$lib/notifications';
	import { restoreDesktopPush } from '$lib/desktop-push';

	let { children, initialUser = null, sessionChecked = false }: { children: import('svelte').Snippet; initialUser?: User | null; sessionChecked?: boolean } = $props();
	let mobileNavigationOpen = $state(false);
	let showSidebar = $derived(page.url.pathname !== '/');
	let clientChecked = $state(false);
	let pathname = $derived(page.url.pathname.replace(/\/$/, '') || '/');
	let financeSubpage = $derived(pathname.startsWith('/finance-app/'));
	let content = $state<HTMLDivElement>();
	// These routes already render their own dashboard link, including workspace details.
	let hasPageBack = $derived(
		['/booking-zoom', '/weekly-progress', '/weekly-progress/new', '/weekly-progress/history', '/workspace'].includes(pathname)
		|| /^\/workspace\/[^/]+$/.test(pathname)
	);
	$effect(() => {
		pathname;
		if (!content || matchMedia('(prefers-reduced-motion: reduce)').matches) return;
		const animation = content.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 180, easing: 'ease-out' });
		return () => animation.cancel();
	});
	let effectiveUser = $derived(clientChecked ? $currentUser : ($currentUser ?? initialUser));
	let auth = $derived(!(sessionChecked || clientChecked) ? 'loading' : effectiveUser ? 'authenticated' : 'unauthenticated');
	let desktopUser = $derived(effectiveUser?.id);
	$effect(() => { if (desktopUser) void restoreDesktopPush(desktopUser); });
	onMount(() => {
        const controller = new AbortController();
        void (async () => {
 restoreLanguage();
		localStorage.removeItem('session');
		if (sessionChecked) {
			setAuthenticated(initialUser);
			clientChecked = true;
			if (initialUser && page.url.pathname === '/') await goto('/dashboard');
			return;
		}
		try {
			const { user } = await api<{ user: User }>('/auth/me', {signal: controller.signal});
            if (controller.signal.aborted) return;
			setAuthenticated(user);
			if (page.url.pathname === '/') await goto('/dashboard');
		} catch {
            if (controller.signal.aborted) return;
			setAuthenticated(null);
			
		} finally {
			if (!controller.signal.aborted) clientChecked = true;
		}
        })();
        return () => controller.abort();
    });
    $effect(() => { if (showSidebar && auth === 'unauthenticated') void goto('/', {replaceState:true}); });
	$effect(() => {
		if (!showSidebar || auth !== 'authenticated') return;
		return startNotifications();
	});
</script>



{#if auth === 'loading'}
	<p role="status" aria-live="polite">{$translate("Memeriksa sesi…")}</p>
{:else if showSidebar && auth === 'authenticated'}
	<div class="feature-shell">
		<Sidebar bind:mobileOpen={mobileNavigationOpen} />
		<div class="feature-content" bind:this={content} inert={mobileNavigationOpen}>
			{#if pathname !== '/dashboard' && !hasPageBack}
				<nav class="page-back"><a class="back-link" href={financeSubpage ? '/finance-app' : '/dashboard'} onclick={financeSubpage ? undefined : goBack}>← {$translate('Kembali')}</a></nav>
			{/if}
			{@render children()}
		</div>
	</div>
{:else if !showSidebar}
	<div class="login-content-frame" bind:this={content}>{@render children()}</div>
{/if}

<style>
	.page-back { padding: var(--his-page-padding) var(--his-page-padding) 0; }
	@media print { .page-back { display: none; } }
	.feature-shell { display: flex; min-height: 100dvh; }
	.feature-content { min-width: 0; flex: 1; overflow-wrap: break-word; }
	@media (max-width: 868px) { .feature-shell { flex-direction: column; } }
</style>