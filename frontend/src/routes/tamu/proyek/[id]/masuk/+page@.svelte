<script lang="ts">
  import { afterNavigate, goto, replaceState } from '$app/navigation';
  import { page } from '$app/state';
  import { api } from '$lib/api';

  const TOKEN_RE = /^[A-Za-z0-9_-]{8,128}$/;
  let state = $state<'checking' | 'not_found'>('checking');

  afterNavigate(() => {
    const raw = location.hash.slice(1);
    replaceState(location.pathname, page.state);
    if (!TOKEN_RE.test(raw)) {
      state = 'not_found';
      return;
    }
    void verify(raw);
  });

  async function verify(token: string) {
    state = 'checking';
    const id = encodeURIComponent(page.params.id ?? '');
    try {
      await api<void>(`/guest/projects/${id}/accept`, { method: 'POST', body: JSON.stringify({ token }) });
      await goto(`/tamu/proyek/${id}`, { replaceState: true });
    } catch {
      state = 'not_found';
    }
  }
</script>

<svelte:head>
  <title>{state === 'not_found' ? '404' : 'Memverifikasi…'}</title>
  <meta name="referrer" content="no-referrer" />
</svelte:head>
<main class="dashboard-page">
  {#if state === 'checking'}
    <p role="status">Sedang memverifikasi…</p>
  {:else}
    <h1>404</h1>
    <p>Halaman tidak ditemukan.</p>
  {/if}
</main>
