<script lang="ts">
  import { financeMenu } from '$lib/finance-menu';
  import { asset } from '$app/paths';
</script>

<svelte:head><title>Finance App | MyHIS</title></svelte:head>
<main class="dashboard-page">
  <header class="dashboard-header"><div><h1>Finance App</h1></div></header>
  <ul class="finance-gallery" aria-label="Menu Finance App">
    {#each financeMenu as item (item.slug)}
      <li>
        <a class="finance-tile" href={`/finance-app/${item.slug}`} data-sveltekit-preload-data="off">
          <div class="finance-art"><img src={asset(`/finance-app/${item.slug}.webp`)} alt="" /></div>
          <span>{item.label}</span>
        </a>
      </li>
    {/each}
  </ul>
</main>

<style>
  .finance-gallery { list-style: none; padding: 0; margin: 0; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: clamp(12px, 2vw, 24px); }
  .finance-tile { display: block; overflow: hidden; text-decoration: none; color: var(--his-text); background: white; border: 1px solid var(--his-border); border-radius: 8px; }
  .finance-tile:is(:hover, :focus-visible) { border-color: var(--his-primary); }
  .finance-tile:focus-visible { outline: 3px solid var(--his-primary); outline-offset: 3px; }
  .finance-art { aspect-ratio: 1; background: var(--his-surface); }
  .finance-art img { display: block; width: 100%; height: 100%; object-fit: cover; }
  .finance-tile span { display: block; padding: 12px 14px; font-weight: 700; }
  @media (max-width: 640px) { .finance-gallery { grid-template-columns: minmax(0, 1fr); } }
</style>
