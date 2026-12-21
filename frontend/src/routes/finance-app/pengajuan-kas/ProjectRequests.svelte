<script lang="ts">
  import GuestBack from '../GuestBack.svelte';
 import { onMount, tick } from 'svelte';
 import type { FinanceProject } from '$lib/finance-projects';
 import { api, download } from '$lib/api';
 import { t as translate } from '$lib/i18n';
 import { PUBLIC_CASH_FORM, formatInboxAmount, inboxColumns, matchesCashRequest, type CashRequest, type InboxFilter } from '$lib/cash-requests';
 import { reviewLabels } from '$lib/cash-requests';
 import './inbox.css';

 let { activeProject, guest = false, initialRequests }: { activeProject: FinanceProject; guest?: boolean; initialRequests?: CashRequest[] } = $props();
 const lifetime = new AbortController();
 let endpoint = $derived(guest ? `/guest/projects/${activeProject.id}/cash-requests` : '/finance/cash-requests');
 const filterFields = [['picId','PIC ID','text'],['date','Tanggal','date'],['sequence','Pengajuan Ke-','numeric'],['month','Bulan','select'],['item','Item Kebutuhan','select'],['description','Keterangan','text'],['amount','Nominal','decimal'],['attachment','Lampiran','select']] as const;
 let rows = $state<CashRequest[]>([]), search = $state(''), loading = $state(true), error = $state(''), message = $state(''), manual = $state('');
 let filters = $state<InboxFilter>({}), draft = $state<InboxFilter>({});
 let selecting = $state(false), selected = $state<number[]>([]), opened = $state<number>();
 let dialog: HTMLDialogElement;
 let detailTitle = $state<HTMLHeadingElement>();
 let filtered = $derived(rows.filter(row => matchesCashRequest(row, search, filters)));
 let index = $derived(filtered.findIndex(row => row.id === opened));
 let detail = $derived(filtered[index]);
 let filterCount = $derived(Object.values(filters).filter(value => value?.trim()).length);

 let formPath = $derived(guest ? `/tamu/proyek/${activeProject.id}/pengajuan-kas/baru` : `${PUBLIC_CASH_FORM}?projectId=${activeProject.id}`);

 async function load() {
   const { signal } = lifetime;
   error = ''; loading = true;
   try {
     const result = await api<{requests:CashRequest[]}>(`${endpoint}?projectId=${activeProject.id}`, {cache:'no-store', signal});
     if (!signal?.aborted) rows = result.requests;
   } catch {
     if (!signal?.aborted) { rows = []; error = 'Pengajuan tidak dapat dimuat. Periksa akses atau coba lagi.'; }
   } finally { if (!signal?.aborted) loading = false; }
 }
 onMount(() => {
   if (initialRequests) { rows = initialRequests; loading = false; }
   else void load();
   return () => lifetime.abort();
 });
 async function copy() {
   const link = new URL(formPath, location.origin).href;
   manual = ''; message = '';
   try { await navigator.clipboard.writeText(link); message = 'Link formulir disalin.'; }
   catch { manual = link; message = 'Salin link secara manual.'; }
 }
 async function attachment(id:number) {
   message = '';
   try { await download(`${endpoint}/${encodeURIComponent(id)}/attachment`, 'Lampiran'); }
   catch { message = 'Lampiran tidak dapat diunduh. Periksa akses Anda.'; }
 }
 function clearSelection() { opened = undefined; selected = []; }
 function toggleSelection() { selecting = !selecting; clearSelection(); }
 function pick(id:number) { selected = selected.includes(id) ? selected.filter(other => other !== id) : [...selected, id]; }
 async function show(id:number) { opened = id; await tick(); detailTitle?.focus({preventScroll:true}); }
 async function close() {
   const id = opened; opened = undefined; await tick();
   document.getElementById(`cash-row-${id}`)?.focus({preventScroll:true});
 }
 function openFilter() { draft = {...filters}; dialog.showModal(); }
 function apply(event:SubmitEvent) { event.preventDefault(); filters = {...draft}; clearSelection(); dialog.close(); }
 function saved(updated:CashRequest) {
   rows = rows.map(row => row.id === updated.id ? updated : row);
   message = 'Pengajuan berhasil disimpan.';
 }
 function detailFields(row: CashRequest) {
   return [['PIC ID',row.picId],['Nama PIC','—'],['Nama Project',activeProject.name],['Tanggal',row.date],['Pengajuan Ke-',String(row.sequence)],['Bulan',row.month],['Item Kebutuhan',row.item],['Keterangan',row.description || '—'],['Nominal',formatInboxAmount(row.amount)]];
 }
</script>

<svelte:head><title>Pengajuan KAS · Finance MyHIS</title></svelte:head>
<main class="cash-table-inbox" data-sveltekit-preload-data="off">
 <div class="inbox-top">
   <label class="inbox-search"><svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="10.5" cy="10.5" r="5.5"/><path d="m15 15 5 5"/></svg><input type="search" aria-label="Search Pengajuan KAS" placeholder="Search Pengajuan KAS" bind:value={search} oninput={clearSelection} /></label>
   <button type="button" onclick={copy}>salin link pengajuan form</button>
 </div>
 {#if message}<p role="status" class="inbox-note">{message}</p>{/if}
 {#if manual}<label class="inbox-note">Link formulir <input readonly value={manual} onfocus={event => event.currentTarget.select()} /></label>{/if}
 <div class="inbox-surface" class:with-detail={Boolean(detail)}>
  <section class="inbox-list" aria-labelledby="inbox-title">
   <header class="inbox-toolbar">
    <div class="inbox-actions">{#if guest}<GuestBack projectId={activeProject.id} />{:else}<a href="/finance-app/pengajuan-kas">Pengajuan KAS</a>{/if}<span aria-hidden="true">›</span><h1 id="inbox-title">{activeProject.name}</h1></div>
    <div class="inbox-actions">
     <a class="inbox-primary" href={formPath} target={guest ? '_self' : '_blank'} rel="noopener"><span aria-hidden="true">＋</span> {$translate('Add')}</a>
     <button type="button" class="inbox-icon" class:active={filterCount > 0} aria-label="Filter" aria-haspopup="dialog" title="Filter" onclick={openFilter}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 7h16M7 12h10m-7 5h4"/></svg>{#if filterCount}<small>{filterCount}</small>{/if}</button>
     <button type="button" class="inbox-icon" class:active={selecting} aria-label={selecting ? 'Cancel Selection' : 'Select Items'} aria-pressed={selecting} title={selecting ? 'Cancel Selection' : 'Select Items'} onclick={toggleSelection}><svg viewBox="0 0 24 24" aria-hidden="true"><rect x="4" y="4" width="16" height="16" rx="2"/><path d={selecting ? 'm8 8 8 8m0-8-8 8' : 'm8 12 3 3 5-6'}/></svg></button>
    </div>
   </header>
   {#if selecting}<p role="status" class="inbox-note">{selected.length} dipilih</p>{/if}
   {#if error}<div class="inbox-note"><p role="alert">{error}</p><button type="button" onclick={() => load()}>Coba lagi</button></div>{/if}
   <!-- svelte-ignore a11y_no_noninteractive_tabindex (keyboard access to the scroll container) -->
   <div class="inbox-scroll" role="region" aria-label="Tabel pengajuan, dapat digulir" tabindex="0">
    <table class:review-table={!guest} aria-label="Pengajuan KAS" aria-busy={loading}>
     <colgroup>{#if selecting}<col class="inbox-narrow" />{/if}{#each inboxColumns as {key} (key)}<col class={'inbox-column-' + key} />{/each}{#if !guest}<col /><col />{/if}<col class="inbox-narrow" /></colgroup>
     <thead><tr>{#if selecting}<th scope="col"><span class="inbox-sr">Pilih</span></th>{/if}{#each inboxColumns as {key,label} (key)}<th scope="col">{label}</th>{/each}{#if !guest}<th scope="col">Status</th><th scope="col">Keterangan keputusan</th>{/if}<th scope="col"><span class="inbox-sr">Aksi lampiran</span></th></tr></thead>
     <tbody>
      {#each filtered as row (row.id)}
       <tr class:is-open={opened === row.id || selected.includes(row.id)}>
        {#if selecting}<td class="inbox-control"><input type="checkbox" checked={selected.includes(row.id)} aria-label={`Pilih pengajuan ${row.id}`} onchange={() => pick(row.id)} /></td>{/if}
        <td>{activeProject.name}{#if !selecting}<button type="button" class="inbox-hit" id={`cash-row-${row.id}`} aria-label={`Lihat detail pengajuan ${row.id}`} aria-expanded={opened === row.id} onclick={() => show(row.id)}></button>{/if}</td>
        <td>{row.month}</td><td>{row.sequence}</td><td>{row.item}</td><td>{formatInboxAmount(row.amount)}</td><td>{row.description || '—'}</td>
        {#if !guest}<td>{reviewLabels[row.status ?? 'pending']}</td><td>{row.decision_note || '—'}</td>{/if}
        <td class="inbox-control">{#if row.hasAttachment}<button type="button" class="inbox-icon" title={$translate('Open File (Lampiran)')} aria-label={`${$translate('Open File (Lampiran)')} ${row.id}`} onclick={() => attachment(row.id)}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 13.5 14 7.5a2 2 0 0 1 3 3l-7 7a4 4 0 0 1-6-6l8-8"/></svg></button>{/if}</td>
       </tr>
      {:else}
       {#if !error}<tr><td class="inbox-empty" colspan={inboxColumns.length + (guest ? 0 : 2) + (selecting ? 2 : 1)}><span role="status">{$translate(loading ? 'Memuat pengajuan…' : 'No items')}</span></td></tr>{/if}
      {/each}
     </tbody>
    </table>
   </div>
  </section>
  {#if detail}
   <aside class="inbox-detail" aria-labelledby="inbox-detail-title">
    <header class="inbox-toolbar"><h2 id="inbox-detail-title" tabindex="-1" bind:this={detailTitle}>{detail.picId || 'Detail pengajuan'}</h2>
     <div class="inbox-actions">
      <button type="button" class="inbox-icon" aria-label={$translate('Prev')} disabled={index <= 0} onclick={() => opened = filtered[index-1]?.id}>‹</button>
      <button type="button" class="inbox-icon" aria-label={$translate('Next')} disabled={index >= filtered.length-1} onclick={() => opened = filtered[index+1]?.id}>›</button>
      <button type="button" class="inbox-icon" aria-label={$translate('Close')} onclick={close}>×</button>
     </div>
    </header>
    <div class="inbox-detail-body">
     <dl>{#if guest || (detail.status ?? 'pending') !== 'pending'}{#each detailFields(detail) as [label,value] (label)}<div><dt>{label}</dt><dd>{value}</dd></div>{/each}{/if}
      <div><dt>Lampiran</dt><dd>{#if detail.hasAttachment}<button type="button" onclick={() => detail && attachment(detail.id)}>{$translate('Open File (Lampiran)')}</button>{:else}—{/if}</dd></div>
     </dl>
     <p>PIC ID diisi sendiri oleh pengaju dan belum diverifikasi.</p>
     {#if !guest}
      {#if (detail.status ?? 'pending') === 'pending'}
       {#await import('./CashReview.svelte') then { default: CashReview }}{#key detail}<CashReview row={{...detail,projectId:detail.projectId ?? activeProject.id}} {saved} refresh={async () => { message = 'Pengajuan telah berubah. Daftar dimuat ulang.'; await load(); }} />{/key}{/await}
      {:else}<p>{reviewLabels[detail.status!]} · {detail.decision_note || '—'}</p>{/if}
     {/if}
    </div>
   </aside>
  {/if}
 </div>
 <dialog bind:this={dialog} aria-labelledby="inbox-filter-title">
  <form onsubmit={apply}>
   <header class="inbox-toolbar"><h2 id="inbox-filter-title">Filter</h2><button type="button" class="inbox-icon" aria-label="Tutup filter" onclick={() => dialog.close()}>×</button></header>
   <div class="inbox-fields">
    {#each filterFields as [key,label,kind] (key)}
     <label>{label}
      {#if kind === 'select'}<select bind:value={draft[key]}><option value="">Semua</option>
       {#if key === 'attachment'}<option value="yes">Ada lampiran</option><option value="no">Tanpa lampiran</option>
       {:else if key === 'month' || key === 'item'}{#each [...new Set(rows.map(row => row[key]))].sort() as value (value)}<option value={value}>{value}</option>{/each}{/if}
      </select>{:else}<input type={kind === 'date' ? 'date' : 'text'} inputmode={kind === 'decimal' || kind === 'numeric' ? kind : undefined} placeholder={key === 'amount' ? 'Rp1,234.50 atau 1234.50' : undefined} pattern={key === 'amount' ? '[ ]*(?:[Rr][Pp][ ]*)?(?:[0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)(?:[.][0-9]{1,2})?[ ]*' : undefined} bind:value={draft[key]} />{/if}
     </label>
    {/each}
   </div>
   <footer class="inbox-toolbar"><button type="button" onclick={() => draft = {}}>{$translate('Clear')}</button><button class="inbox-primary" type="submit">{$translate('Done')}</button></footer>
  </form>
 </dialog>
</main>

<style>
 .cash-table-inbox table.review-table { min-width:78rem }
</style>
