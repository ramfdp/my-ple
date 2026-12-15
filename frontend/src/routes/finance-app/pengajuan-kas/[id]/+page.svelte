<script lang="ts">
  import { page } from '$app/state';
  import ProjectDetail from '../../dashboard-project/ProjectDetail.svelte';
  import ProjectRequests from '../ProjectRequests.svelte';
</script>

{#key page.params.id}
  <ProjectDetail id={page.params.id ?? ''} back="/finance-app/pengajuan-kas" title="Pengajuan KAS">
    {#snippet children(project)}
      <ProjectRequests activeProject={project} />
    {/snippet}
  </ProjectDetail>
{/key}
