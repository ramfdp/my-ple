<script lang="ts">
  import { api, APIError } from '$lib/api';
  import { guestLabel, invitation, type FinanceGuest } from '$lib/finance-guest-access';
  import { onMount } from 'svelte';
  import { subscribeChanges } from '$lib/realtime';
  let { projectId }: { projectId: string } = $props();
  const path = () => `/finance/projects/${encodeURIComponent(projectId)}/guests`;
  let guests = $state<FinanceGuest[]>([]);
  let picCode = $state('');
  let address = $state(''), message = $state(''), error = $state(''), busy = $state(false);
  let open = $state(false), loaded = $state(false), loadError = $state('');
  let latest = 0;

  async function refresh() {
    const request = ++latest;
    try {
      const data = await api<{ guests: typeof guests }>(path());
      if (request === latest) { guests = data.guests; loaded = true; loadError = ''; }
    } catch {
      if (request === latest) loadError = 'Daftar tamu gagal dimuat.';
    }
  }
  function opened(event: Event) {
    open = (event.currentTarget as HTMLDetailsElement).open;
    if (open) void refresh();
  }
  onMount(() => subscribeChanges(['finance-guests.changed'], () => {
    if (open) return refresh();
  }, change => change.entityId === projectId));
  async function change(email: string, guest?: FinanceGuest, revoke = false) {
    const label = guest && guestLabel(guest);
    if (busy || (revoke && !confirm(`Cabut akses proyek untuk ${label}?`))) return;
    busy = true; message = ''; error = '';
    try {
      const body = guest ? { email } : invitation(email, picCode);
      const result = await api<{ guest_name?: string } | undefined>(path(), { method: revoke ? 'DELETE' : 'POST', body: JSON.stringify(body) });
      const recipient = result?.guest_name?.trim() || label;
      message = revoke ? `Akses ${label} dicabut.` : recipient ? `Tautan masuk untuk ${recipient} telah dikirim.` : 'Tautan masuk telah dikirim.';
      await refresh();
      if (!guest) { address = ''; picCode = ''; }
    } catch (cause) {
      error = cause instanceof APIError && cause.status === 502 ? 'Email gagal dikirim. Silakan kirim ulang.' : 'Perubahan akses gagal. Silakan coba lagi.';
      await refresh();
    } finally {
      busy = false;
    }
  }
</script>

<details ontoggle={opened}>
  <summary>Akses tamu {#if loaded}<span class="count">{guests.length}</span>{/if}</summary>
  <div class="body">
  <form onsubmit={(event) => { event.preventDefault(); void change(address); }}>
    <label>Email tamu <input type="email" placeholder="nama@perusahaan.com" required maxlength="254" bind:value={address} /></label>
    <label>Kode PIC <input type="text" inputmode="numeric" pattern="[0-9]+" required title="Gunakan angka 0–9 saja" bind:value={picCode} /></label>
    <button class="invite" type="submit" disabled={busy}>Undang tamu</button>
  </form>
  {#if message}<p role="status">{message}</p>{/if}
  {#if error}<p role="alert">{error}</p>{/if}
  {#if loadError}<p role="alert">{loadError} <button onclick={refresh}>Coba lagi</button></p>{/if}
  {#if guests.length}
  <ul aria-label="Tamu dengan akses proyek" aria-live="polite">
    {#each guests as guest (guest.email)}
      <li><div class="guest"><strong>{guestLabel(guest)}</strong>{#if guestLabel(guest) !== guest.email}<span class="email">{guest.email}</span>{/if}</div>
        <span class="status" class:accepted={guest.accepted}>{guest.accepted ? 'Sudah masuk' : 'Menunggu penerimaan'}</span>
        <div class="actions">
        <button disabled={busy} onclick={() => change(guest.email, guest)}>Kirim ulang</button>
        <button class="revoke" disabled={busy} onclick={() => change(guest.email, guest, true)}>Cabut akses</button>
        </div>
      </li>
    {/each}
  </ul>
  {:else if !loadError}<p class="empty">{loaded ? 'Belum ada tamu yang diberi akses.' : 'Memuat daftar tamu…'}</p>{/if}
  </div>
</details>

<style>
  details { margin-block: 1rem; border: 1px solid var(--his-border); border-radius: .8rem; background: white; }
  summary { padding: 1rem 1.15rem; cursor: pointer; font-weight: 700; }
  .count { margin-left: .35rem; padding: .12rem .5rem; border-radius: 1rem; background: #edf3f5; font-size: .8rem; }
  .body { padding: 0 1.15rem 1rem; }
  .body form { display: flex; align-items: end; flex-wrap: wrap; gap: .65rem; }
  label { flex: 1 1 16rem; max-width: 30rem; font-weight: 600; }
  button { border: 1px solid var(--his-border); background: white; border-radius: .45rem; color: inherit; }
  button.invite { background: var(--his-primary,#25485c); color: white; }
  button.revoke { color: #9a3030; }
  ul { list-style: none; margin: 1rem 0 0; padding: 0; }
  li { display: grid; grid-template-columns: minmax(0,1fr) minmax(10rem,.5fr) auto; align-items: center; gap: .75rem; padding: .85rem 0; border-top: 1px solid var(--his-border); }
  li strong, .email { overflow-wrap: anywhere; }
  .guest { display: flex; flex-wrap: wrap; align-items: baseline; gap: .25rem .65rem; min-width: 0; }
  .email { color: #526572; font-size: .88rem; }
  .status { justify-self: start; padding: .25rem .65rem; border-radius: 1rem; font-size: .82rem; background: #fff3d8; color: #79530f; }
  .status.accepted { background: #e2f3e9; color: #225c3c; }
  .actions { display: flex; flex-wrap: wrap; gap: .4rem; }
  .empty { margin-bottom: 0; color: #526572; }
  @media (max-width: 700px) {
    li { grid-template-columns: 1fr; gap: .5rem; }
  }
</style>
