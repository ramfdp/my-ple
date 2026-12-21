<script lang="ts">
  import GuestBack from '../GuestBack.svelte';
  import { onMount, tick } from 'svelte';
  import { api, APIError } from '$lib/api';
  import { t as translate } from '$lib/i18n';
  import { monthFor } from '$lib/cash-requests';
  import { localDate, rupiah } from '$lib/finance-dashboard';
  import { categories, subCategories, groupJournal, journalColumns, journalFilters, journalPath as internalPath, journalPayload, journalValues, matchesJournal,
    type JournalDraft, type JournalEntry, type JournalFilters, type JournalGroup } from '$lib/finance-journal';
  import type { FinanceProject } from '$lib/finance-projects';
  import '../pengajuan-kas/inbox.css';
  import './journal.css';

  let { activeProject, guest = false, picCode = '' }: { activeProject: FinanceProject; guest?: boolean; picCode?: string } = $props();
  let journalPath = $derived(guest ? `/guest/projects/${activeProject.id}/journal` : internalPath);

  type Panel = 'chart' | 'table';
  type Modal = { mode: 'filter'; panel: Panel } | { mode: 'form'; entry?: JournalEntry } | { mode: 'delete'; entry: JournalEntry };
  const revision = (entry: JournalEntry) => ({ 'If-Match': `"${entry.revision}"` });
  const pathFor = (entry: JournalEntry) => `${journalPath}/${entry.id}`;
  const blank = (): JournalDraft => ({ uniqueId: '', date: '', projectId: activeProject.id, category: '', subCategory: '', amount: '', description: '' });

  let rows = $state<JournalEntry[]>([]);
  let search = $state(''), loading = $state(true), loadError = $state(''), notice = $state('');
  let filters = $state<Record<Panel, JournalFilters>>({ chart: {}, table: {} });
  let filterDraft = $state<JournalFilters>({});
  let expanded = $state<Panel>(), project = $state<JournalGroup>();
  let opened = $state<number>(), selecting = $state(false), selected = $state<number[]>([]);
  let tableRows = $derived(rows.filter(row => matchesJournal(row, search, filters.table)));
  let chartGroups = $derived(groupJournal(rows.filter(row => matchesJournal(row, search, filters.chart))));
  let tableGroups = $derived(groupJournal(tableRows));
  let projectChoices = $derived(groupJournal(rows));
  let monthChoices = $derived([...new Set(rows.map(row => row.date.slice(5, 7)))].sort().map(month => monthFor(`2000-${month}-01`)));
  let subChoices = $derived(rows.some(row => !row.subCategory) ? [...subCategories, '(empty)'] : subCategories);
  let max = $derived(chartGroups.reduce((maximum, group) => group.total > maximum ? group.total : maximum, 0n));
  let fullTable = $derived(expanded === 'table' || project !== undefined);
  let visibleRows = $derived(tableRows.filter(row => expanded === 'table' || row.projectId === project?.id));
  const pageSize = 50;
  let pageIndex = $state(0);
  let pageCount = $derived(Math.ceil(visibleRows.length / pageSize));
  let currentPage = $derived(Math.max(0, Math.min(pageIndex, pageCount - 1)));
  let pageRows = $derived(visibleRows.slice(currentPage * pageSize, (currentPage + 1) * pageSize));
  let tableScroll = $state<HTMLDivElement>();
  let index = $derived(visibleRows.findIndex(row => row.id === opened));
  let detail = $derived(expanded !== 'chart' && fullTable ? visibleRows[index] : undefined);

  let dialog: HTMLDialogElement;
  let detailTitle = $state<HTMLHeadingElement>();
  let modal = $state<Modal>(), busy = $state(false), error = $state(''), stale = $state(false);
  let draft = $state<JournalDraft>(blank());
  let original = '';
  let lifetime: AbortController;

  onMount(() => {
    lifetime = new AbortController();
    void load();
    return () => lifetime.abort();
  });
  async function load() {
    loading = true; loadError = '';
    try {
      const result = await api<{ entries: JournalEntry[] }>(`${journalPath}?projectId=${activeProject.id}`, { cache: 'no-store', signal: lifetime.signal });
      if (lifetime.signal.aborted) return;
      rows = result.entries;
      if (!rows.some(row => row.id === opened)) opened = undefined;
    } catch {
      if (!lifetime.signal.aborted) { rows = []; clearRows(); loadError = 'Jurnal tidak dapat dimuat. Periksa akses atau coba lagi.'; }
    } finally { if (!lifetime.signal.aborted) loading = false; }
  }

  function changePage(next: number) {
    opened = undefined;
    pageIndex = next;
    tableScroll?.scrollTo(0, 0);
  }
  function clearRows() { changePage(0); selected = []; }
  function setExpanded(panel?: Panel) { expanded = panel; selecting = false; clearRows(); }
  function setProject(group?: JournalGroup) { project = group; clearRows(); }
  function reset() { search = ''; filters = { chart: {}, table: {} }; project = undefined; setExpanded(); }
  function pick(id: number) { selected = selected.includes(id) ? selected.filter(other => other !== id) : [...selected, id]; }
  async function show(id: number) {
    opened = id;
    if (index >= 0) pageIndex = Math.floor(index / pageSize);
    await tick();
    detailTitle?.focus({ preventScroll: true });
  }
  async function closeDetail() {
    const id = opened;
    opened = undefined;
    await tick();
    document.getElementById(`journal-row-${id}`)?.focus({ preventScroll: true });
  }

  async function openModal(next: Modal) {
    error = ''; stale = false; modal = next;
    await tick();
    if (dialog.isConnected && !dialog.open) dialog.showModal();
  }
  function closeModal() { dialog.close(); modal = undefined; }
  function cancelModal() {
    if (busy) return;
    if (modal?.mode === 'form' && JSON.stringify(draft) !== original
      && !window.confirm('Discard changes? Perubahan yang belum disimpan akan hilang.')) return;
    closeModal();
  }
  function openFilter(panel: Panel) { filterDraft = { ...filters[panel] }; void openModal({ mode: 'filter', panel }); }
  function applyFilter(event: SubmitEvent, panel: Panel) {
    event.preventDefault(); filters[panel] = { ...filterDraft };
    if (panel === 'table') clearRows();
    closeModal();
  }
  function openForm(entry?: JournalEntry) {
    draft = entry ? { uniqueId: entry.uniqueId, date: entry.date, projectId: entry.projectId, category: entry.category,
      subCategory: entry.subCategory, amount: entry.amount, description: entry.description }
      : { ...blank(), uniqueId: Array.from(crypto.getRandomValues(new Uint8Array(4)), byte => byte.toString(16).padStart(2, '0')).join(''), date: localDate() };
    original = JSON.stringify(draft);
    void openModal({ mode: 'form', entry });
  }
  function onCategory(event: Event) {
    draft.category = (event.currentTarget as HTMLSelectElement).value;
    if (draft.category !== 'TEAM') draft.subCategory = '';
  }
  function mutationError(cause: unknown, editing: boolean, deleting = false) {
    const status = cause instanceof APIError ? cause.status : 0;
    stale = editing && (status === 412 || status === 404);
    error = stale ? 'Jurnal atau proyek sudah berubah atau dihapus. Muat ulang data sebelum melanjutkan.'
      : status === 409 && !deleting ? 'UniqueID jurnal sudah digunakan.'
      : status === 404 ? 'Proyek jurnal tidak ditemukan. Muat ulang daftar proyek.'
      : cause instanceof APIError ? cause.message : deleting ? 'Jurnal tidak dapat dihapus.' : 'Perubahan tidak dapat disimpan.';
  }
  async function reloadAfterConflict() { closeModal(); notice = ''; await load(); }
  async function save(event: SubmitEvent, entry?: JournalEntry) {
    event.preventDefault();
    if (busy || stale || (guest && !entry && !picCode)) return;
    const fields = journalPayload(draft, [activeProject]);
    if (typeof fields === 'string') { error = fields; return; }
    busy = true; notice = ''; error = '';
    try {
      const result = await api<{ entry: JournalEntry }>(entry ? pathFor(entry) : journalPath, {
        method: entry ? 'PATCH' : 'POST', headers: entry ? revision(entry) : undefined, body: JSON.stringify(fields), signal: lifetime.signal
      });
      if (lifetime.signal.aborted) return;
      rows = entry ? rows.map(row => row.id === entry.id ? result.entry : row) : [...rows, result.entry];
      if (opened !== undefined && !visibleRows.some(row => row.id === opened)) opened = undefined;
      closeModal();
      notice = entry ? 'Jurnal berhasil diperbarui.' : 'Jurnal berhasil ditambahkan.';
    } catch (cause) { if (!lifetime.signal.aborted) mutationError(cause, !!entry); }
    finally { if (!lifetime.signal.aborted) busy = false; }
  }
  async function remove(entry: JournalEntry) {
    if (busy || stale) return;
    busy = true; notice = ''; error = '';
    try {
      await api<void>(pathFor(entry), { method: 'DELETE', headers: revision(entry), signal: lifetime.signal });
      if (lifetime.signal.aborted) return;
      rows = rows.filter(row => row.id !== entry.id);
      selected = selected.filter(id => id !== entry.id);
      closeModal();
      await closeDetail();
      notice = 'Jurnal berhasil dihapus.';
    } catch (cause) { if (!lifetime.signal.aborted) mutationError(cause, true, true); }
    finally { if (!lifetime.signal.aborted) busy = false; }
  }
</script>

<svelte:head><title>Jurnal · Finance MyHIS</title></svelte:head>

{#snippet panelActions(panel: Panel)}
  <div class="inbox-actions">
    <button type="button" class="inbox-primary" aria-haspopup="dialog" disabled={loading || busy || !!loadError} onclick={() => openForm()}><span aria-hidden="true">＋</span> {$translate('Add')}</button>
    <button type="button" class="inbox-icon" class:active={Object.values(filters[panel]).some(value => value?.trim())} aria-label="Filter" title="Filter" aria-haspopup="dialog" onclick={() => openFilter(panel)}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 7h16M7 12h10m-7 5h4"/></svg>
    </button>
    {#if panel === 'table' && expanded === 'table'}
      <button type="button" class="inbox-icon" class:active={selecting} aria-label={selecting ? 'Cancel Selection' : 'Select Items'} title={selecting ? 'Cancel Selection' : 'Select Items'} aria-pressed={selecting} onclick={() => { selecting = !selecting; opened = undefined; selected = []; }}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="4" y="4" width="16" height="16" rx="2"/><path d={selecting ? 'm8 8 8 8m0-8-8 8' : 'm8 12 3 3 5-6'}/></svg>
      </button>
    {/if}
    <button type="button" class="inbox-icon" aria-label={expanded === panel ? 'Collapse' : 'Expand'} title={expanded === panel ? 'Collapse' : 'Expand'} onclick={() => setExpanded(expanded === panel ? undefined : panel)}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d={expanded === panel ? 'M5 19l5-5m-5 0h5v5M19 5l-5 5m0-5v5h5' : 'M9 15l-5 5m0-5v5h5M15 9l5-5m-5 0h5v5'}/></svg>
    </button>
  </div>
{/snippet}

<main class="cash-table-inbox journal" data-sveltekit-preload-data="off">
  <header class="inbox-toolbar journal-heading">
    <div class="inbox-actions">{#if guest}<GuestBack projectId={activeProject.id} />{:else}<a href="/finance-app/jurnal">Jurnal</a>{/if}<span aria-hidden="true">›</span><h1>{activeProject.name}</h1></div>
    <div class="inbox-actions journal-top-actions">
      <label class="inbox-search">
        <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="10.5" cy="10.5" r="5.5"/><path d="m15 15 5 5"/></svg>
        <input type="search" aria-label={$translate('Search Jurnal')} placeholder={$translate('Search Jurnal')} bind:value={search} oninput={clearRows} />
      </label>
      <button type="button" class="inbox-icon journal-reset" onclick={reset}>{$translate('Reset Dashboard')}</button>
    </div>
  </header>
  <p class="inbox-note journal-explainer">Jurnal terpisah dari transaksi KAS; tidak ada pencatatan otomatis ke KAS. Bulan dihitung dari Tanggal.</p>
  {#if notice}<p role="status" class="inbox-note">{notice}</p>{/if}
  {#if loadError}<div class="inbox-note"><p role="alert">{loadError}</p><button type="button" onclick={load}>Coba lagi</button></div>{/if}
  <div class="journal-workspace" class:with-detail={!!detail}>
    <div class="journal-panels" class:expanded={expanded !== undefined}>
      {#if expanded !== 'table'}
        <section class="journal-panel" aria-labelledby="journal-chart" aria-busy={loading}>
          <header class="inbox-toolbar"><h2 id="journal-chart">Statistik Jurnal</h2>{@render panelActions('chart')}</header>
          <figure class="journal-chart">
            <figcaption><span aria-hidden="true"></span>SUM Jumlah</figcaption>
            {#if chartGroups.length}
              <div class="journal-chart-scroll">
                <ul class="journal-bars" style:--chart-min-width={`${chartGroups.length * 5.5}rem`}>
                  {#each chartGroups as group (group.id)}
                    <li title={`${group.name}: ${rupiah(group.total)}`}>
                      <div class="journal-bar-track"><span class="journal-bar" style:height={`${Number(group.total * 10000n / max) / 100}%`}></span></div>
                      <span class="journal-x-label">{group.name}</span><span class="inbox-sr">: {rupiah(group.total)}</span>
                    </li>
                  {/each}
                </ul>
              </div>
              <p class="journal-axis">Nama Project</p>
            {:else if !loadError}<p class="journal-empty" role="status">{loading ? 'Memuat jurnal…' : 'No items'}</p>{/if}
          </figure>
        </section>
      {/if}
      {#if expanded !== 'chart'}
        <section class="journal-panel" aria-labelledby="journal-table" aria-busy={loading}>
          <header class="inbox-toolbar"><h2 id="journal-table">Tabel Jurnal</h2>{@render panelActions('table')}</header>
          {#if selecting}<p class="inbox-note" role="status">{selected.length} dipilih</p>{/if}
          {#if fullTable}
            {#if project && expanded !== 'table'}
              <div class="journal-group-title"><button type="button" class="inbox-icon" onclick={() => setProject()}>‹ Nama Project</button><strong>{project.name}</strong></div>
            {/if}
            <!-- svelte-ignore a11y_no_noninteractive_tabindex (keyboard access to the scroll container) -->
            <div bind:this={tableScroll} class="inbox-scroll" role="region" aria-label="Tabel jurnal, dapat digulir" tabindex="0">
              <table aria-label="Jurnal">
                <colgroup>{#if selecting}<col class="inbox-narrow" />{/if}{#each journalColumns as [key] (key)}<col class={'journal-col-' + key} />{/each}</colgroup>
                <thead><tr>{#if selecting}<th scope="col"><span class="inbox-sr">Pilih</span></th>{/if}
                  {#each journalColumns as [key, label] (key)}<th scope="col">{label}</th>{/each}
                </tr></thead>
                <tbody>
                  {#each pageRows as row (row.id)}
                    {@const values = journalValues(row)}
                    <tr class:is-open={opened === row.id || selected.includes(row.id)}>
                      {#if selecting}<td class="inbox-control"><input type="checkbox" checked={selected.includes(row.id)} aria-label={`Pilih ${row.uniqueId}`} onchange={() => pick(row.id)} /></td>{/if}
                      {#each journalColumns as [key] (key)}
                        <td title={values[key]}>{values[key]}{#if key === 'project' && !selecting}<button type="button" class="inbox-hit" id={`journal-row-${row.id}`} aria-label={`Lihat detail ${row.uniqueId}`} aria-expanded={opened === row.id} onclick={() => show(row.id)}></button>{/if}</td>
                      {/each}
                    </tr>
                  {:else}
                    {#if !loadError}<tr><td class="inbox-empty" colspan={journalColumns.length + (selecting ? 1 : 0)}><span role="status">{loading ? 'Memuat jurnal…' : 'No items'}</span></td></tr>{/if}
                  {/each}
                </tbody>
              </table>
            </div>
            {#if pageCount > 1}
              <nav class="inbox-toolbar" aria-label="Halaman jurnal">
                <button class="inbox-icon journal-reset" disabled={currentPage === 0} onclick={() => changePage(currentPage - 1)}>Sebelumnya</button>
                <span aria-live="polite">{currentPage + 1} / {pageCount}</span>
                <button class="inbox-icon journal-reset" disabled={currentPage + 1 >= pageCount} onclick={() => changePage(currentPage + 1)}>Berikutnya</button>
              </nav>
            {/if}
          {:else}
            <div class="journal-group-title"><strong>Nama Project</strong></div>
            <div class="journal-groups">
              {#each tableGroups as group (group.id)}
                <button type="button" class="journal-group" onclick={() => setProject(group)}><span>{group.name}</span><span>{rupiah(group.total)}</span><span aria-hidden="true">›</span></button>
              {:else}
                {#if !loadError}<p class="journal-empty" role="status">{loading ? 'Memuat jurnal…' : 'No items'}</p>{/if}
              {/each}
            </div>
          {/if}
        </section>
      {/if}
    </div>
    {#if detail}
      {@const row = detail}
      {@const values = journalValues(row)}
      <aside class="inbox-detail journal-panel" aria-label="Detail Jurnal">
        <header class="inbox-toolbar">
          <h2 tabindex="-1" bind:this={detailTitle}>{row.projectName}</h2>
          <div class="inbox-actions">
            <button type="button" class="inbox-icon" disabled={index <= 0} onclick={() => show(visibleRows[index - 1].id)}>Prev</button>
            <button type="button" class="inbox-icon" disabled={index + 1 >= visibleRows.length} onclick={() => show(visibleRows[index + 1].id)}>Next</button>
            <button type="button" class="inbox-icon" onclick={closeDetail}>Close</button>
          </div>
        </header>
        <div class="inbox-detail-body">
          <div class="inbox-actions journal-edit-actions">
            <button type="button" class="inbox-primary" aria-haspopup="dialog" disabled={busy || loading} onclick={() => openForm(row)}>Edit</button>
            <button type="button" class="inbox-icon" aria-haspopup="dialog" disabled={busy || loading} onclick={() => openModal({ mode: 'delete', entry: row })}>Delete</button>
          </div>
          <dl>{#each journalFilters as [key, label] (key)}
            {#if key !== 'subCategory' || row.category === 'TEAM'}<div><dt>{label}</dt><dd>{values[key] || '—'}</dd></div>{/if}
          {/each}</dl>
        </div>
      </aside>
    {/if}
  </div>

  <dialog bind:this={dialog} aria-labelledby="journal-dialog-title" oncancel={(event) => { event.preventDefault(); cancelModal(); }}>
    {#if modal?.mode === 'filter'}
      {@const panel = modal.panel}
      <header class="inbox-toolbar"><h2 id="journal-dialog-title">Filter</h2><span>{panel === 'chart' ? 'Statistik Jurnal' : 'Tabel Jurnal'}</span></header>
      <form onsubmit={(event) => applyFilter(event, panel)}>
        <div class="inbox-fields">
          {#each journalFilters as [key, label, kind] (key)}
            <div class="journal-field"><label for={`journal-filter-${key}`}>{label}</label>
              {#if kind === 'select'}
                <select id={`journal-filter-${key}`} bind:value={filterDraft[key]}>
                  <option value="">Semua</option>
                  {#if key === 'project'}
                    {#each projectChoices as choice (choice.id)}<option value={String(choice.id)}>{choice.name}</option>{/each}
                  {:else}
                    {#each key === 'month' ? monthChoices : key === 'category' ? categories : subChoices as choice (choice)}<option value={choice}>{choice}</option>{/each}
                  {/if}
                </select>
              {:else}
                <input id={`journal-filter-${key}`} type={kind === 'date' ? 'date' : 'text'} inputmode={kind === 'money' ? 'decimal' : undefined} bind:value={filterDraft[key]} />
              {/if}
            </div>
          {/each}
        </div>
        <footer class="inbox-toolbar"><button type="button" class="inbox-icon" onclick={() => filterDraft = {}}>Clear</button><div class="inbox-actions"><button type="button" class="inbox-icon" onclick={cancelModal}>Cancel</button><button type="submit" class="inbox-primary">Done</button></div></footer>
      </form>
    {:else if modal?.mode === 'form'}
      {@const entry = modal.entry}
      <header class="inbox-toolbar"><h2 id="journal-dialog-title">Jurnal Form</h2></header>
      <form novalidate onsubmit={(event) => save(event, entry)}>
        <fieldset class="inbox-fields" disabled={busy || stale}>
          {#if guest}<label>PIC ID<input readonly value={entry ? entry.picId : picCode} /></label>{/if}
          <div class="journal-field"><label for="journal-id"><span id="journal-id-label">UniqueID</span><span aria-hidden="true"> *</span></label><input id="journal-id" aria-labelledby="journal-id-label" required bind:value={draft.uniqueId} /></div>
          <div class="journal-field"><label for="journal-date"><span id="journal-date-label">Tanggal</span><span aria-hidden="true"> *</span></label><input id="journal-date" aria-labelledby="journal-date-label" type="date" required bind:value={draft.date} /></div>
          <div class="journal-field"><label for="journal-month"><span id="journal-month-label">Bulan</span><span aria-hidden="true"> *</span></label><input id="journal-month" aria-labelledby="journal-month-label" readonly value={monthFor(draft.date)} /></div>
          <div class="journal-field"><label for="journal-project"><span id="journal-project-label">Nama Project</span><span aria-hidden="true"> *</span></label>
            <input id="journal-project" aria-labelledby="journal-project-label" readonly value={activeProject.name} />
          </div>
          <div class="journal-field"><label for="journal-category"><span id="journal-category-label">Kategori</span><span aria-hidden="true"> *</span></label>
            <select id="journal-category" aria-labelledby="journal-category-label" required value={draft.category} onchange={onCategory}>
              <option value="">Pilih…</option>{#each categories as category (category)}<option value={category}>{category}</option>{/each}
            </select>
          </div>
          {#if draft.category === 'TEAM'}
            <div class="journal-field"><label for="journal-sub-category"><span id="journal-sub-label">Sub Kategori</span><span aria-hidden="true"> *</span></label>
              <select id="journal-sub-category" aria-labelledby="journal-sub-label" required bind:value={draft.subCategory}><option value="">Pilih…</option>{#each subCategories as category (category)}<option value={category}>{category}</option>{/each}</select>
            </div>
          {/if}
          <div class="journal-field"><label for="journal-amount"><span id="journal-amount-label">Jumlah</span><span aria-hidden="true"> *</span></label><input id="journal-amount" aria-labelledby="journal-amount-label" inputmode="decimal" required bind:value={draft.amount} placeholder="Rp" /></div>
          <div class="journal-field"><label for="journal-description">Keterangan</label><textarea id="journal-description" rows="3" bind:value={draft.description}></textarea></div>
        </fieldset>
        {#if guest && !entry && !picCode}<p class="inbox-note" role="alert">PIC ID belum tersedia untuk akun tamu ini. Hubungi admin proyek.</p>{/if}
        {#if error}<p role="alert" class="inbox-note">{error}</p>{/if}
        <footer class="inbox-toolbar"><button type="button" class="inbox-icon" disabled={busy} onclick={cancelModal}>Cancel</button>
          <div class="inbox-actions">
            {#if stale}<button type="button" class="inbox-icon" onclick={reloadAfterConflict}>Muat ulang data</button>{/if}
            <button type="submit" class="inbox-primary" disabled={busy || stale || (guest && !entry && !picCode)}>Save</button>
          </div>
        </footer>
      </form>
    {:else if modal?.mode === 'delete'}
      {@const entry = modal.entry}
      <header class="inbox-toolbar"><h2 id="journal-dialog-title">Hapus jurnal?</h2></header>
      <p class="inbox-note">Jurnal {entry.uniqueId} akan dihapus. Tindakan ini tidak dapat dibatalkan.</p>
      {#if error}<p role="alert" class="inbox-note">{error}</p>{/if}
      <footer class="inbox-toolbar"><button type="button" class="inbox-icon" disabled={busy} onclick={cancelModal}>Cancel</button>
        {#if stale}<button type="button" class="inbox-primary" onclick={reloadAfterConflict}>Muat ulang data</button>
        {:else}<button type="button" class="inbox-primary" disabled={busy} onclick={() => remove(entry)}>Delete</button>{/if}
      </footer>
    {/if}
  </dialog>
</main>
