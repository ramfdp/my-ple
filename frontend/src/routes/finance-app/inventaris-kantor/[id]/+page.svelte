<script lang="ts">
  import { page } from '$app/state';
  import ProjectInventory from '../ProjectInventory.svelte';
</script>

{#key page.params.id}
  <ProjectInventory projectId={page.params.id ?? ''} />
{/key}
