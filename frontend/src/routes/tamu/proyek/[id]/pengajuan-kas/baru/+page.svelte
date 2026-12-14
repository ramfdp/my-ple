<script lang="ts">
  import CashRequestForm from '../../../../../form/pengajuan-kas/CashRequestForm.svelte';
  import type { PageProps } from './$types';
  let { data }: PageProps = $props();
</script>

{#if data.project}<CashRequestForm project={data.project} picCode={data.picCode} />{/if}