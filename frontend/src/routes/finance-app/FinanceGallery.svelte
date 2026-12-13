<script lang="ts">
  import { financeMenu } from '$lib/finance-menu';
  let { base = '/finance-app', projectName }: { base?: string; projectName?: string } = $props();
  import { asset } from '$app/paths';
</script>

<svelte:head><title>Finance App | MyHIS</title></svelte:head>
<main class="dashboard-page">
  <header class="dashboard-header finance-header"><div><h1>Finance App{projectName ? ` · ${projectName}` : ''}</h1></div></header>
  <ul class="dashboard-menu menu-grid finance-gallery" aria-label="Menu Finance App">
    {#each financeMenu as item (item.slug)}
      <li>
        <a class="finance-tile" href={`${base}/${item.slug}`} data-sveltekit-preload-data="off">
          <div class="finance-art"><img src={asset(`/finance-app/${item.slug}.webp`)} alt="" /></div>
          <span>{item.label}</span>
        </a>
      </li>
    {/each}
  </ul>
</main>

<style>
  .finance-header { padding-bottom: clamp(20px, 4vw, 40px); }
  .finance-gallery { list-style: none; padding: 0; margin-block: 0; }
  .finance-tile { display: block; overflow: hidden; text-decoration: none; color: var(--his-text); background: white; border: 1px solid var(--his-border); border-radius: 8px; }
  .finance-tile:is(:hover, :focus-visible) { border-color: var(--his-primary); }
  .finance-tile:focus-visible { outline: 3px solid var(--his-primary); outline-offset: 3px; }
  .finance-art { height: clamp(144px, 18vw, 200px); background: var(--his-surface); }
  .finance-art img { display: block; width: 100%; height: 100%; object-fit: contain; }
  .finance-tile span { display: block; padding: 12px 14px; font-weight: 700; }
</style>
