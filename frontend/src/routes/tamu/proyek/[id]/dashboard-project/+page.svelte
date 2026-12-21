<script lang="ts">
  import ProjectDashboard from '../../../../finance-app/dashboard-project/ProjectDashboard.svelte';
  import type { PageProps } from './$types';
  let { data }: PageProps = $props();
</script>

{#key data.project.id}
  <ProjectDashboard guestProject={data.project} initialEntries={data.entries} />
{/key}
