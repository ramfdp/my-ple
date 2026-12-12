<script lang="ts">
  import { api, APIError } from '$lib/api';
  let { projectId }: { projectId: string } = $props();
  const path = () => `/finance/projects/${encodeURIComponent(projectId)}/guests`;
  let guests = $state<{email: string; accepted: boolean}[]>([]);
  let address = $state(''), message = $state(''), error = $state(''), busy = $state(false);

  async function refresh() {
    guests = (await api<{ guests: typeof guests }>(path())).guests;
  }
  async function opened(event: Event) {
    if (!(event.currentTarget as HTMLDetailsElement).open) return;
    busy = true;
    try { await refresh(); error = ''; }
    catch { error = 'Daftar tamu gagal dimuat.'; }
    finally { busy = false; }
  }
  async function change(email: string, revoke = false) {
    if (busy || (revoke && !confirm(`Cabut akses proyek untuk ${email}?`))) return;
    busy = true; message = ''; error = '';
    try {
      await api(path(), { method: revoke ? 'DELETE' : 'POST', body: JSON.stringify({ email }) });
      message = revoke ? `Akses ${email} dicabut.` : `Tautan dikirim ke ${email}.`;
      address = '';
    } catch (cause) {
      error = cause instanceof APIError && cause.status === 502 ? 'Email gagal dikirim. Silakan kirim ulang.' : 'Perubahan akses gagal. Silakan coba lagi.';
    } finally {
      try { await refresh(); } catch { error ||= 'Daftar tamu gagal dimuat.'; }
      busy = false;
    }
  }
</script>

<details ontoggle={opened}>
  <summary>Akses tamu</summary>
  <form onsubmit={(event) => { event.preventDefault(); void change(address); }}>
    <label>Email tamu <input type="email" required maxlength="254" bind:value={address} /></label>
    <button type="submit" disabled={busy}>Undang tamu</button>
  </form>
  {#if message}<p role="status">{message}</p>{/if}
  {#if error}<p role="alert">{error}</p>{/if}
  <ul>
    {#each guests as guest (guest.email)}
      <li>{guest.email} · {guest.accepted ? 'Sudah masuk' : 'Menunggu penerimaan'}
        <button disabled={busy} onclick={() => change(guest.email)}>Kirim ulang</button>
        <button disabled={busy} onclick={() => change(guest.email, true)}>Cabut akses</button>
      </li>
    {/each}
  </ul>
</details>

<style>
  details { margin-block: 1rem; }
  summary { cursor: pointer; font-weight: 600; }
  form, li { display: flex; align-items: center; gap: .65rem; flex-wrap: wrap; margin-block: .7rem; }
  ul { padding: 0; }
</style>
