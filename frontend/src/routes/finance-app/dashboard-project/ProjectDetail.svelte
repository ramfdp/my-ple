<script lang="ts">
  import { onMount, type Snippet } from 'svelte';
  import { api, APIError } from '$lib/api';
  import type { FinanceProject } from '$lib/finance-projects';
  import '../pengajuan-kas/inbox.css';

  let { id, back, title, children }: {
    id: string; back: string; title: string; children: Snippet<[FinanceProject]>;
  } = $props();
  let project = $state<FinanceProject>(), loading = $state(true), message = $state('');
  const lifetime = new AbortController();

  async function load() {
    loading = true;
    try {
      const result = await api<{ project: FinanceProject }>(`/finance/projects/${encodeURIComponent(id)}`,
        { cache: 'no-store', signal: lifetime.signal });
      if (!lifetime.signal.aborted) project = result.project;
    } catch (cause) {
      if (!lifetime.signal.aborted) message = cause instanceof APIError && [400, 404].includes(cause.status)
        ? 'Proyek tidak ditemukan.'
        : 'Proyek tidak dapat dimuat.';
    } finally {
      if (!lifetime.signal.aborted) loading = false;
    }
  }

  onMount(() => { void load(); return () => lifetime.abort(); });
</script>

{#if project}
  {@render children(project)}
{:else}
  <main class="cash-table-inbox">
    <div class="inbox-toolbar"><a href={back}>{title}</a></div>
    {#if loading}
      <p role="status">Memuat proyek?</p>
    {:else}
      <p role="alert">{message}</p>
      <button type="button" onclick={load}>Coba lagi</button>
    {/if}
  </main>
{/if}
