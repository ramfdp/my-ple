<script lang="ts">
  import { page } from '$app/state';
  import ProjectDetail from '../../dashboard-project/ProjectDetail.svelte';
  import ProjectExpenses from '../ProjectExpenses.svelte';
</script>

{#key page.params.id}
  <ProjectDetail id={page.params.id ?? ''} back="/finance-app/pengeluaran-kas" title="Pengeluaran KAS">
    {#snippet children(project)}
      <ProjectExpenses activeProject={project} />
    {/snippet}
  </ProjectDetail>
{/key}
