<script lang="ts">
  import ProjectRequests from '../../../../finance-app/pengajuan-kas/ProjectRequests.svelte';
  import type { PageProps } from './$types';
  let { data }: PageProps = $props();
</script>

{#key data.project.id}
  <ProjectRequests activeProject={data.project} guest initialRequests={data.requests} />
{/key}
