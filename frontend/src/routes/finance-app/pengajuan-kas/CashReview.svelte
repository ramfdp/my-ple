<script lang="ts">
 import { untrack } from 'svelte';
 import { upload, APIError } from '$lib/api';
 import { items, monthFor, reviewLabels, reviewForm, reviewPayload, type CashRequest, type ReviewStatus } from '$lib/cash-requests';
 let { row, saved, refresh }: { row:CashRequest; saved:(row:CashRequest)=>void; refresh:()=>Promise<void> } = $props();
 // Each request opens a new keyed editor with its own unsaved draft.
 let draft = $state<CashRequest>(untrack(() => ({...row})));
 let decision = $state<'approved'|'rejected'>(), note = $state(''), busy = $state(false), error = $state('');
 let files = $state<FileList>();
 let form: HTMLFormElement;
 function choose(status:'approved'|'rejected') {
   if (form.reportValidity()) { decision = status; error = ''; }
 }
 async function submit(event: SubmitEvent) {
   event.preventDefault();
   if (busy || (row.status ?? 'pending') !== 'pending') return;
   error = ''; busy = true;
   try {
     const fields = reviewPayload(draft, decision ?? 'pending', note);
     const body = reviewForm(fields, files?.[0]);
     const result = await upload<{status:ReviewStatus;revision:number}>('/finance/cash-requests/' + row.id,
       body, 'PUT', {'If-Match': JSON.stringify(String(row.revision))});
     saved({...row,...fields,...result,hasAttachment:row.hasAttachment || body.has('attachment'),month:monthFor(fields.date)});
   } catch (cause) {
     if (cause instanceof APIError && [404,409,412].includes(cause.status)) await refresh();
     else error = cause instanceof Error ? cause.message : 'Pengajuan gagal disimpan.';
   } finally { busy = false; }
 }
</script>

<form bind:this={form} onsubmit={submit} aria-busy={busy}>
 <fieldset disabled={busy || !!decision}>
  <legend>Rincian pengajuan</legend>
  <label>PIC ID<input bind:value={draft.picId} required maxlength="120" /></label>
  <label>Tanggal<input type="date" bind:value={draft.date} required /></label>
  <label>Pengajuan Ke-<input type="number" bind:value={draft.sequence} min="1" max="2147483647" required /></label>
  <label>Item Kebutuhan<select bind:value={draft.item}>{#each items as item}<option>{item}</option>{/each}</select></label>
  <label>Keterangan pengajuan<textarea bind:value={draft.description} maxlength="2000"></textarea></label>
  <label>Nominal<input inputmode="decimal" bind:value={draft.amount} required /></label>
  <label>Lampiran (PDF, PNG, JPEG, maks. 2 MiB)<input type="file" bind:files accept="application/pdf,image/png,image/jpeg" /></label>
 </fieldset>
 {#if error}<p role="alert">{error}</p>{/if}
 {#if decision}
  <label>Keterangan (opsional)<textarea bind:value={note} maxlength="2000" disabled={busy}></textarea></label>
  <button disabled={busy}>Konfirmasi {reviewLabels[decision]}</button>
  <button type="button" disabled={busy} onclick={() => { decision = undefined; note = ''; }}>Batal</button>
 {:else}
  <button disabled={busy}>Simpan perubahan</button>
  {#if !row.projectId}<p>ACC memerlukan proyek.</p>{/if}
  <div class="decisions">
   <button class="approve" disabled={busy || !row.projectId} type="button" onclick={() => choose('approved')}>ACC</button>
   <button class="reject" disabled={busy} type="button" onclick={() => choose('rejected')}>Tidak ACC</button>
  </div>
 {/if}
 {#if busy}<p role="status">Menyimpan pengajuan…</p>{/if}
</form>
<style>
 fieldset,label {display:grid;gap:.35rem} fieldset {border:0;margin:0;padding:0;gap:.75rem}
 legend {font-weight:bold;margin-bottom:.7rem} button,.decisions {margin-top:.7rem}
 .decisions {display:flex;gap:.5rem} .approve,.reject {color:white;border:0;border-radius:.35rem;padding:.55rem 1rem}
 .approve {background:#167042} .reject {background:#aa2632}
</style>
