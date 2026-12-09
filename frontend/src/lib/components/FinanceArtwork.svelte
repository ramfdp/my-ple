<script lang="ts">
  import type { financeMenu } from '$lib/finance-menu';
  let { art }: { art: (typeof financeMenu)[number]['art'] } = $props();
</script>
<svg viewBox="0 0 240 240" aria-hidden="true" focusable="false">
  {#if art === 'dashboard'}
    {#each ['#badfd0','#ffd59b','#c5dff5','#ddd1ef','#bde5d5','#f7bab7','#ffe39c','#b9dbea','#c9e5aa'] as color, i}
      <rect x={40 + (i % 3) * 54} y={40 + Math.floor(i / 3) * 54} width="54" height="54" fill={color}/>
    {/each}
    <g fill="none" stroke="#173944" stroke-width="3" stroke-linecap="round" stroke-linejoin="round">
      <path d="M54 60h26v19H54z m0 0 13 10 13-10 M111 55h20v29h-20z m4-20h12 m-12 6h12 M164 57h23v18h-23z m11 18v7 m-7 0h14"/>
      <path d="M54 108h23v22H54z m2 7h19 M111 104h19v29h-19z m4-21h11 m-11 7h11 m-11 7h9 M167 112a8 8 0 1 0 16 0 8 8 0 0 0-16 0m14 7 8 8"/>
      <path d="M58 159h18v27H58z m5-29h8 M110 156h21v30h-21z m5-24h11 m-11 9h11 m-11 7h11 M161 165h28v19h-28z m0-1v-22l24 4v5 m-4 4h6"/>
    </g>
  {:else if art === 'request' || art === 'spend'}
    <circle cx="120" cy="120" r="78" fill={art === 'request' ? 'var(--his-primary)' : '#3977a8'}/>
    <g stroke="white" fill="none" stroke-width="6" stroke-linecap="round" stroke-linejoin="round">
      <circle cx="120" cy="97" r="24"/><path d="M120 83v28 m9-22h-13a5 5 0 0 0 0 10h8a5 5 0 0 1 0 10h-13"/>
      {#if art === 'request'}<path d="m70 153 23-16 32 7m-55 9 16 18h50l32-26-10-6-29 10h-23"/>
      {:else}<path d="M120 128v39 m-17-16 17 16 17-16 M85 171h70"/>{/if}
    </g>
  {:else if art === 'inventory'}
    <path d="M48 174h145" stroke="var(--his-text)" stroke-width="5" stroke-linecap="round"/>
    <rect x="55" y="75" width="26" height="97" rx="3" fill="#34576a"/><rect x="85" y="62" width="25" height="110" rx="3" fill="#ceb076"/>
    <rect x="114" y="83" width="27" height="89" rx="3" fill="#548c78"/><rect x="145" y="69" width="28" height="103" rx="3" fill="#bc6860"/>
    <path d="M62 97h12m18-12h11m18 17h13m18-11h13" stroke="white" stroke-width="4"/>
  {:else}
    <rect x="65" y="55" width="110" height="131" rx="10" fill="var(--his-primary)"/>
    <path d="M91 55v131m17-96h43m-43 20h43m-43 20h34m-34 20h28" stroke="white" stroke-width="5" stroke-linecap="round"/>
  {/if}
</svg>
<style>svg { display: block; width: 100%; height: 100%; }</style>
