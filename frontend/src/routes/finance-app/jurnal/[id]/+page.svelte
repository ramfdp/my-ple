<script lang="ts">
  import { page } from '$app/state';
  import ProjectDetail from '../../dashboard-project/ProjectDetail.svelte';
  import ProjectJournal from '../ProjectJournal.svelte';
</script>

{#key page.params.id}
  <ProjectDetail id={page.params.id ?? ''} back="/finance-app/jurnal" title="Jurnal">
    {#snippet children(project)}
      <ProjectJournal activeProject={project} />
    {/snippet}
  </ProjectDetail>
{/key}
