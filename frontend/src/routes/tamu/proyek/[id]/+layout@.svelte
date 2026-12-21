<script lang="ts">
  import '$lib/styles/base.css';
  import '$lib/styles/dashboard.css';
  let { children } = $props();
</script>

<svelte:head><link rel="icon" type="image/webp" href="/harmoni%20insan%20phooto.webp" /></svelte:head>
{@render children()}
