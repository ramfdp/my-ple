<script lang="ts">
  import ProjectInventory from '../../../../finance-app/inventaris-kantor/ProjectInventory.svelte';
  import type { PageProps } from './$types';
  let { data }: PageProps = $props();
</script>

{#key data.project.id}
  <ProjectInventory projectId={String(data.project.id)} guestProject={data.project} picCode={data.picCode} />
{/key}
