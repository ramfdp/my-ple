<script lang="ts">
  import ProjectJournal from '../../../../finance-app/jurnal/ProjectJournal.svelte';
  import ProjectInventory from '../../../../finance-app/inventaris-kantor/ProjectInventory.svelte';
  import ProjectExpenses from '../../../../finance-app/pengeluaran-kas/ProjectExpenses.svelte';
  import ProjectRequests from '../../../../finance-app/pengajuan-kas/ProjectRequests.svelte';
  import ProjectDashboard from '../../../../finance-app/dashboard-project/ProjectDashboard.svelte';
  import type { PageProps } from './$types';
  let { data }: PageProps = $props();
</script>

{#if data.project}
  {#key `${data.project.id}/${data.feature}`}
    {#if data.feature === 'jurnal'}
      <ProjectJournal activeProject={data.project} guest />
    {:else if data.feature === 'inventaris-kantor'}
      <ProjectInventory projectId={String(data.project.id)} guest />
    {:else if data.feature === 'pengeluaran-kas'}
      <ProjectExpenses activeProject={data.project} picCode={data.picCode} guest />
    {:else if data.feature === 'pengajuan-kas'}
      <ProjectRequests activeProject={data.project} guest />
    {:else if data.feature === 'dashboard-project'}
      <ProjectDashboard  guest />
    {/if}
  {/key}
{/if}