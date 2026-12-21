<script lang="ts">
  import { page } from '$app/state';
  import SessionShell from '$lib/components/SessionShell.svelte';
  import { PUBLIC_CASH_FORM } from '$lib/cash-requests';
  import '$lib/styles/base.css';
import '$lib/styles/login.css';
import '$lib/styles/dashboard.css';
import '$lib/styles/weekly-progress.css';
import '$lib/styles/booking-zoom.css';
  let { children, data } = $props();
</script>
<svelte:head><link rel="icon" type="image/webp" href="/harmoni%20insan%20phooto.webp" /></svelte:head>
{#if page.url.pathname === PUBLIC_CASH_FORM || /^\/tamu\/proyek\/[^/]+(?:\/(?:masuk|dashboard-project|jurnal|inventaris-kantor|pengeluaran-kas|pengajuan-kas(?:\/baru)?))?\/?$/.test(page.url.pathname)}
  {@render children()}
{:else}
  <SessionShell initialUser={data.initialUser} sessionChecked={data.sessionChecked}>{@render children()}</SessionShell>
{/if}
