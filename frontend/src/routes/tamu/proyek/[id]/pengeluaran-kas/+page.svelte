<script lang="ts">
  import ProjectExpenses from '../../../../finance-app/pengeluaran-kas/ProjectExpenses.svelte';
  import type { PageProps } from './$types';
  let { data }: PageProps = $props();
</script>

{#key data.project.id}
  <ProjectExpenses activeProject={data.project} picCode={data.picCode} guest />
{/key}
