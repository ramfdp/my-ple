<script lang="ts">
  import { page } from '$app/state';
  import { api } from '$lib/api';
  import type { FinanceProject } from '$lib/finance-projects';
  import '../projects.css';

  const panels = [
    ['Akumulasi KAS','Belum ada data untuk grafik akumulasi kas.','Grafik'],
    ['Kas Keluar','Belum ada transaksi kas keluar yang tersedia.','Transaksi'],
    ['Kas Masuk','Belum ada transaksi kas masuk yang tersedia.','Transaksi'],
    ['Saldo','Saldo belum tersedia.','Ringkasan'],
    ['Rekap Pengajuan KAS','Belum ada data untuk grafik pengajuan kas.','Grafik']
  ];
  let project = $state<FinanceProject>(), failed = $state(false), retry = $state(0);
  $effect(() => {
    const id = page.params.id; void retry;
    const controller = new AbortController();
    project = undefined; failed = false;
    api<{project:FinanceProject}>(`/finance/projects/${encodeURIComponent(id ?? '')}`, { signal:controller.signal })
      .then(result => { if (!controller.signal.aborted) project = result.project; })
      .catch(() => { if (!controller.signal.aborted) failed = true; });
    return () => controller.abort();
  });
</script>
<svelte:head><title>{project?.name ?? 'Detail proyek'} | Finance App</title></svelte:head>
<main class="dashboard-page project-page" data-sveltekit-preload-data="off">
  <a href="/finance-app/dashboard-project">← Dashboard Project</a>
  <header><h1>{project?.name ?? 'Detail proyek'}</h1></header>
  {#if failed}<p role="alert">Proyek tidak dapat dimuat.</p><button onclick={() => retry++}>Coba lagi</button>
  {:else if !project}<p role="status">Memuat proyek…</p>
  {:else}<div class="project-panels">
    {#each panels as [title, empty, kind] (title)}
      <details open><summary>{title}</summary><div class="panel-body"><small>{kind}</small>
        {#if kind === 'Grafik'}
          <svg viewBox="0 0 360 100" width="100%" height="100" aria-hidden="true" style="color:var(--his-border)">
            <path d="M15 12V88H350" fill="none" stroke="currentColor" />
            <path d="M16 31H350 M16 50H350 M16 69H350" fill="none" stroke="currentColor" stroke-dasharray="3 5" />
          </svg>
        {/if}
        <p>{empty}</p></div></details>
    {/each}
  </div>{/if}
</main>
