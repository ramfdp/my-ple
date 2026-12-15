<script lang="ts">
  import ProjectJournal from '../../../../finance-app/jurnal/ProjectJournal.svelte';
  import type { PageProps } from './$types';
  let { data }: PageProps = $props();
</script>

{#key data.project.id}
  <ProjectJournal activeProject={data.project} picCode={data.picCode} guest />
{/key}
