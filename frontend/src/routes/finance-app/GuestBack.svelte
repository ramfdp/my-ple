<script lang="ts">
  let { projectId }: { projectId: string | number } = $props();
</script>

<a class="guest-back" href={`/tamu/proyek/${projectId}`}>
  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path d="M20 12H4m7-7-7 7 7 7" />
  </svg>
  Kembali ke Finance App
</a>

<style>
  a.guest-back {
    display: inline-flex;
    align-items: center;
    gap: .5rem;
    padding: .6rem .85rem;
    border: 1px solid #99d8cf;
    border-radius: .75rem;
    background: #effcf8;
    color: #115e59;
    font-size: .875rem;
    font-weight: 600;
    text-decoration: none;
  }
  a.guest-back:hover { background: #ccfbef; border-color: #31988c; }
  a.guest-back:focus-visible { outline: 3px solid #0f766e; outline-offset: 3px; }
</style>
