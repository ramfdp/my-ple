<script lang="ts">
  import GuestBack from '../../finance-app/GuestBack.svelte';
 import { goto } from '$app/navigation';
 import type { FinanceProject } from '$lib/finance-projects';
 let { project, picCode = '' }: { project?: FinanceProject; picCode?: string } = $props();
 import { onMount } from 'svelte';
 import { apiUrl } from '$lib/api';
 import { items, monthFor, validationError } from '$lib/cash-requests';
 import '$lib/styles/cash-requests.css';
 let date = $state(''), busy = $state(false), success = $state(false), error = $state('');
 function today() { const d = new Date(); return `${d.getFullYear()}-${String(d.getMonth()+1).padStart(2,'0')}-${String(d.getDate()).padStart(2,'0')}`; }
 onMount(() => { date = today(); });
 async function submit(e:SubmitEvent) {
   e.preventDefault(); if (busy || (project && !picCode)) return;
   const form = e.currentTarget as HTMLFormElement, data = new FormData(form);
   const attachment = (form.elements.namedItem('attachment') as HTMLInputElement).files?.[0];
   if (project) data.set('picId', picCode);
   if (!attachment) data.delete('attachment');
   const projectId = project ? String(project.id) : new URLSearchParams(location.search).get('projectId');
   if (projectId !== null) data.set('projectId', projectId);
   for (const key of ['picId','sequence','description']) data.set(key,String(data.get(key)).trim());
   error = !data.get('picId') || !data.get('sequence') ? 'Isi PIC ID dan Pengajuan Ke-.' : validationError({item:String(data.get('item')),amount:String(data.get('amount')),attachment});
   if (error) return;
   busy = true;
   try {
     const endpoint = project ? `/guest/projects/${project.id}/cash-requests` : '/public/cash-requests';
     const res = await fetch(apiUrl + endpoint, {method:'POST',body:data,credentials:project ? 'include' : 'omit'});
     if (project && res.status === 401) { location.replace(`/tamu/proyek/${project.id}/masuk`); return; }
     if (!res.ok) throw new Error(res.status===429 ? 'Terlalu banyak pengajuan. Coba lagi nanti.' : `Pengajuan belum terkirim (${res.status}). Periksa isian dan coba lagi.`);
     if (project) await goto(`/tamu/proyek/${project.id}/pengajuan-kas`);
     else success = true;
   } catch (cause) { error = cause instanceof TypeError ? 'Tidak dapat terhubung. Periksa koneksi Anda.' : cause instanceof Error ? cause.message : 'Gagal mengirim pengajuan.'; }
   finally { busy=false; }
 }
</script>
<svelte:head><title>Form Pengajuan KAS · MyHIS</title></svelte:head>
<main class="cash public-cash"><article class="cash-card">
 <header>{#if project}<GuestBack projectId={project.id} /><div class="cash-kicker">{project.name}</div>{:else}<span class="cash-kicker">MyHIS / Finance</span>{/if}<h1>Pengajuan KAS</h1></header>
 {#if success}<section role="status"><h2>Pengajuan berhasil dikirim</h2><p>Tim Finance telah menerima pengajuan Anda.</p></section>
 <button onclick={() => {success=false; date=today();}}>Buat pengajuan baru</button>
 {:else}<p>Isi rincian kebutuhan dana Anda. Kolom bertanda * wajib diisi.</p>
 <form onsubmit={submit} onreset={() => {error=''; queueMicrotask(() => date=today());}}>
 <fieldset disabled={busy} class="cash-grid"><legend class="sr-only">Rincian pengajuan</legend>
 <label>PIC ID <span>*</span><input name="picId" readonly={Boolean(project)} value={project ? picCode : undefined} maxlength="120" required /></label>
 <label>Tanggal <span>*</span><input type="date" name="date" required bind:value={date} /></label>
 <label>Pengajuan Ke- <span>*</span><input name="sequence" type="number" min="1" max="2147483647" step="1" required /></label>
 <label>Bulan<input disabled value={monthFor(date)} /></label>
 <label class="wide">Item Kebutuhan <span>*</span><input list="cash-items" name="item" placeholder="Cari atau pilih item" required autocomplete="off" /></label>
 <datalist id="cash-items">{#each items as item}<option value={item}></option>{/each}</datalist>
 <label class="wide">Keterangan<textarea name="description" maxlength="2000" rows="3"></textarea></label>
 <label>Nominal <span>*</span><small>Rp</small><input name="amount" type="text" inputmode="decimal" required placeholder="0.00" /></label>
 <label>Lampiran<small>PDF, PNG, JPEG · Maks. 2 MiB</small><input type="file" name="attachment" accept="application/pdf,image/png,image/jpeg" /></label>
 </fieldset>
 {#if project && !picCode}<p role="alert">PIC ID belum tersedia untuk akun tamu ini. Hubungi admin proyek.</p>{/if}
 {#if error}<p role="alert">{error}</p>{/if}
 <footer><button disabled={busy} type="reset">Reset</button> <button class="cash-primary" disabled={busy || Boolean(project && !picCode)} type="submit">{busy?'Mengirim…':'Kirim pengajuan'}</button></footer>
 </form>{/if}
</article></main>