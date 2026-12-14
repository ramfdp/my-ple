<script lang="ts">
  import FinanceGallery from '../../../finance-app/FinanceGallery.svelte';
  import { api } from '$lib/api';
  import type { PageProps } from './$types';
  let { data }: PageProps = $props();
  let failure = $state('');
  async function logout(id: number) {
    try {
      await api(`/guest/projects/${id}/logout`, { method: 'POST' });
      location.assign(`/tamu/proyek/${id}/masuk`);
    } catch { failure = 'Gagal keluar. Silakan coba lagi.'; }
  }
</script>

{#if data.project}
  <FinanceGallery base={`/tamu/proyek/${data.project.id}`} projectName={data.project.name} />
  {#if data.guestName}<p>Tamu: {data.guestName}</p>{/if}
  <button onclick={() => data.project && logout(data.project.id)}>Keluar dari proyek</button>
  {#if failure}<p role="alert">{failure}</p>{/if}
{/if}
