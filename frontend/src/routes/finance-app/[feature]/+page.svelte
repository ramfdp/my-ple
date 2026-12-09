<script lang="ts">
  import type { PageProps } from './$types';
  let { data }: PageProps = $props();
</script>
<svelte:head><title>{data.label} | Finance App</title></svelte:head>
<main class="dashboard-page">
  <nav aria-label="Lokasi"><a href="/finance-app" data-sveltekit-preload-data="off">Finance App</a> / <span aria-current="page">{data.label}</span></nav>
  <h1>{data.label}</h1>
  <p>Fitur ini belum tersedia.</p>
</main>
