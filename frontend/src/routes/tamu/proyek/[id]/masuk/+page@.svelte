<script lang="ts">
  import { afterNavigate, goto, replaceState } from '$app/navigation';
  import { page } from '$app/state';
  import { api, APIError } from '$lib/api';
  let token = $state(''), email = $state(''), status = $state(''), error = $state(''), busy = $state(false);
  afterNavigate(() => {
    token = location.hash.slice(1);
    if (token) void submit();
  });
  async function submit(event?: SubmitEvent) {
    event?.preventDefault();
    if (busy) return;
    busy = true; error = ''; status = '';
    const id = encodeURIComponent(page.params.id ?? '');
    try {
      if (token) {
        await api<void>(`/guest/projects/${id}/accept`, { method: 'POST', body: JSON.stringify({ token }) });
        await goto(`/tamu/proyek/${id}`, { replaceState: true });
      } else {
        await api<void>(`/guest/projects/${id}/request-link`, { method: 'POST', body: JSON.stringify({ email }) });
        status = 'Jika email Anda memiliki akses, tautan masuk akan dikirim.';
      }
    } catch (cause) {
      if (token && cause instanceof APIError && cause.status === 401) {
        replaceState(location.pathname, page.state);
        token = ''; error = 'Tautan sudah tidak berlaku. Minta tautan baru melalui email.';
      } else error = 'Permintaan gagal. Silakan coba lagi.';
    } finally { busy = false; }
  }
</script>

<svelte:head><title>Akses tamu | Dashboard Proyek</title><meta name="referrer" content="no-referrer" /></svelte:head>
<main class="dashboard-page">
  <h1>Akses tamu proyek</h1>
  {#if token && busy}
    <p role="status">Sedang masuk…</p>
  {:else}
    <form onsubmit={submit}>
      {#if !token}<label>Email undangan <input required type="email" maxlength="254" autocomplete="email" bind:value={email} /></label>{/if}
      <button disabled={busy} type="submit">{token ? 'Coba lagi' : 'Kirim tautan masuk'}</button>
    </form>
  {/if}
  {#if status}<p role="status">{status}</p>{/if}
  {#if error}<p role="alert">{error}</p>{/if}
</main>
