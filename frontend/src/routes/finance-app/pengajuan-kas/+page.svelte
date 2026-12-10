<script lang="ts">
 import { onMount } from 'svelte';
 import { api, download } from '$lib/api';
 import { PUBLIC_CASH_FORM, type CashRequest } from '$lib/cash-requests';
 import '$lib/styles/cash-requests.css';
 let rows=$state<CashRequest[]>([]), search=$state(''), loading=$state(true), error=$state(''), message=$state(''), manual=$state('');
 let filtered=$derived(rows.filter(row => [row.picId,row.item,row.date,row.month,row.sequence,row.amount,row.description].join(' ').toLowerCase().includes(search.trim().toLowerCase())));
 const currency=new Intl.NumberFormat('id-ID',{style:'currency',currency:'IDR',maximumFractionDigits:2});
 async function load() {
   error=''; loading=true;
   try { rows=(await api<{requests:CashRequest[]}>('/finance/cash-requests',{cache:'no-store'})).requests; }
   catch { rows=[]; error='Pengajuan tidak dapat dimuat. Periksa akses atau coba lagi.'; }
   finally { loading=false; }
 }
 onMount(() => {void load();});
 async function copy() {
  const link=new URL(PUBLIC_CASH_FORM,location.origin).href;
  manual=''; message='';
  try {await navigator.clipboard.writeText(link); message='Link formulir disalin.';}
  catch {manual=link; message='Salin link secara manual.';}
 }
 async function attachment(id:number) {
  try {await download(`/finance/cash-requests/${encodeURIComponent(id)}/attachment`, 'Lampiran');}
  catch {message='Lampiran tidak dapat diunduh. Periksa akses Anda.';}
 }
</script>
<svelte:head><title>Pengajuan KAS · Finance MyHIS</title></svelte:head>
<main class="cash cash-inbox"><article class="cash-card"><header class="cash-bar"><div><span class="cash-kicker">Finance / Kotak masuk</span><h1>Pengajuan KAS</h1></div>
 <button class="cash-primary" onclick={copy}>salin link pengajuan form</button></header>
 <p role="status">{message}</p>
 {#if manual}<label>Link formulir<input readonly value={manual} onfocus={e=>e.currentTarget.select()} /></label>{/if}
 <p>PIC ID diisi sendiri oleh pengaju dan belum diverifikasi.</p>
 <label>Cari pengajuan<input type="search" placeholder="PIC ID, tanggal, item, atau keterangan" bind:value={search} /></label>
 {#if loading}<p role="status">Memuat pengajuan…</p>{:else if error}<p role="alert">{error}</p><button onclick={load}>Coba lagi</button>
 {:else}<p role="status">{filtered.length} ditampilkan · {rows.length} total</p>
 {#each filtered as row (row.id)}<details><summary><strong>{row.item}</strong> · {currency.format(Number(row.amount))}<br/><small>PIC ID: {row.picId} · {row.date}</small></summary>
 <dl><dt>PIC ID (diisi pengaju)</dt><dd>{row.picId}</dd><dt>Tanggal</dt><dd>{row.date}</dd><dt>Pengajuan Ke-</dt><dd>{row.sequence}</dd><dt>Bulan</dt><dd>{row.month}</dd><dt>Item Kebutuhan</dt><dd>{row.item}</dd><dt>Keterangan</dt><dd>{row.description || '—'}</dd><dt>Nominal</dt><dd>{currency.format(Number(row.amount))}</dd><dt>Lampiran</dt><dd>{#if row.hasAttachment}<button onclick={()=>attachment(row.id)}>Unduh lampiran</button>{:else}Tidak ada{/if}</dd></dl></details>
 {:else}<p>{rows.length?'Tidak ada pengajuan yang cocok.':'Belum ada pengajuan.'}</p>{/each}{/if}
</article></main>
