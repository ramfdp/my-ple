<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { api, APIError, download, upload } from '$lib/api';
  import { monthFor } from '$lib/cash-requests';
  import { expenseColumns, expenseFilters, expenseFilterOptions, expenseValues, matchesExpense, type CashExpense, type ExpenseFilter } from '$lib/cash-expenses';
  import { attachmentAccept, entryBody, entryError, entryItems, entriesPath, formFields, formTitle, kindLabels, localDate, maxSequence, type Draft } from '$lib/finance-dashboard';
  import type { FinanceProject } from '$lib/finance-projects';
  import '../pengajuan-kas/inbox.css';

  const source = 'pengeluaran';
  const kinds = ['in', 'out'] as const;
  type Modal = { mode: 'filter' } | { mode: 'form'; entry?: CashExpense } | { mode: 'delete'; entry: CashExpense };
  const entryPath = (entry: CashExpense) => entriesPath(String(entry.projectId), entry.id);
  const revision = (entry: CashExpense) => ({ 'If-Match': `"${entry.revision}"` });
  const blank = (): Draft => ({ kind: '', picId: '', date: '', sequence: undefined, item: '', description: '', amount: '' });

  let rows = $state<CashExpense[]>([]), search = $state(''), loading = $state(true), loadError = $state(''), notice = $state('');
  let filters = $state<ExpenseFilter>({}), filterDraft = $state<ExpenseFilter>({});
  let kindDraft = $state<string[]>();
  let selecting = $state(false), selected = $state<number[]>([]), opened = $state<number>();
  let filtered = $derived(rows.filter(row => matchesExpense(row, search, filters)));
  let index = $derived(filtered.findIndex(row => row.id === opened));
  let detail = $derived(filtered[index]);
  let filterCount = $derived(Object.values(filters).filter(value => typeof value === 'string' ? value.trim() : value?.length).length);

  let dialog: HTMLDialogElement;
  let detailTitle = $state<HTMLHeadingElement>();
  let modal = $state<Modal>(), busy = $state(false), error = $state(''), stale = $state(false);
  let draft = $state<Draft>(blank()), projectId = $state<number>(), file = $state<File>(), clearProof = $state(false);
  let projects = $state<FinanceProject[]>([]), projectsLoading = $state(false), projectsError = $state('');
  let original = '';
  let lifetime: AbortController;

  onMount(() => {
    lifetime = new AbortController();
    void load();
    return () => lifetime.abort();
  });

  async function load() {
    loadError = ''; loading = true;
    try {
      const result = await api<{ entries: CashExpense[] }>('/finance/cash-expenses', { cache: 'no-store', signal: lifetime.signal });
      if (lifetime.signal.aborted) return false;
      rows = result.entries;
      const ids = new Set(rows.map(row => row.id));
      selected = selected.filter(id => ids.has(id));
      if (opened !== undefined && !ids.has(opened)) opened = undefined;
      return true;
    } catch {
      if (!lifetime.signal.aborted) {
        rows = []; clearSelection();
        loadError = 'Pengeluaran tidak dapat dimuat. Periksa akses atau coba lagi.';
      }
      return false;
    } finally { if (!lifetime.signal.aborted) loading = false; }
  }

  async function loadProjects() {
    if (projectsLoading) return;
    projectsLoading = true; projectsError = ''; projects = [];
    try {
      const result = await api<{ projects: FinanceProject[] }>('/finance/projects', { cache: 'no-store', signal: lifetime.signal });
      if (!lifetime.signal.aborted) projects = result.projects;
    } catch {
      if (!lifetime.signal.aborted) projectsError = 'Proyek tidak dapat dimuat.';
    } finally { if (!lifetime.signal.aborted) projectsLoading = false; }
  }

  function clearSelection() { opened = undefined; selected = []; }
  function clearSearch() { search = ''; clearSelection(); }
  function toggleSelection() { selecting = !selecting; clearSelection(); }
  function pick(id: number) { selected = selected.includes(id) ? selected.filter(other => other !== id) : [...selected, id]; }
  async function show(id: number) { opened = id; await tick(); detailTitle?.focus({ preventScroll: true }); }
  async function closeDetail() {
    const id = opened; opened = undefined; await tick();
    document.getElementById(`expense-row-${id}`)?.focus({ preventScroll: true });
  }

  async function openModal(next: Modal) {
    error = ''; stale = false; modal = next;
    await tick();
    if (dialog.isConnected && !dialog.open) dialog.showModal();
  }
  function closeModal() { dialog.close(); modal = undefined; file = undefined; clearProof = false; }
  function cancelModal() {
    if (busy) return;
    if (modal?.mode === 'filter' && kindDraft) { kindDraft = undefined; return; }
    if (modal?.mode === 'form' && !stale && (file || clearProof || JSON.stringify({ draft, projectId }) !== original)
      && !window.confirm('Discard changes? Perubahan yang belum disimpan akan hilang.')) return;
    closeModal();
  }
  function openFilter() { filterDraft = { ...filters }; void openModal({ mode: 'filter' }); }
  function applyFilter(event: SubmitEvent) { event.preventDefault(); filters = { ...filterDraft }; clearSelection(); closeModal(); }
  function toggleKind(value: string, checked: boolean) {
    if (kindDraft) kindDraft = checked ? [...kindDraft, value] : kindDraft.filter(kind => kind !== value);
  }
  function applyKinds(event: SubmitEvent) { event.preventDefault(); filterDraft.kind = kindDraft; kindDraft = undefined; }

  function openForm(entry?: CashExpense) {
    draft = entry ? { kind: entry.kind, picId: entry.picId, date: entry.date, sequence: entry.sequence,
      item: entry.item, description: entry.description, amount: entry.amount } : { ...blank(), date: localDate() };
    projectId = entry?.projectId;
    original = JSON.stringify({ draft, projectId }); file = undefined; clearProof = false;
    void openModal({ mode: 'form', entry });
    if (!entry) void loadProjects();
  }
  function chooseProof(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    if (input.files?.[0]) file = input.files[0];
    input.value = '';
  }
  async function openProof(entry: CashExpense) {
    const from = modal;
    try { await download(`${entryPath(entry)}/attachment`, `bukti-transaksi-${entry.id}`); }
    catch {
      if (lifetime.signal.aborted) return;
      if (from && from === modal) error = 'Bukti transaksi tidak dapat dibuka.';
      else notice = 'Bukti transaksi tidak dapat dibuka.';
    }
  }
  function mutationError(cause: unknown, editing: boolean) {
    stale = editing && cause instanceof APIError && [404, 409, 412].includes(cause.status);
    error = stale ? 'Transaksi sudah berubah atau dihapus. Muat ulang data sebelum melanjutkan.'
      : cause instanceof APIError ? cause.message : 'Perubahan tidak dapat disimpan.';
  }
  async function reloadAfterConflict() { closeModal(); notice = ''; await load(); }
  async function save(event: SubmitEvent, entry?: CashExpense) {
    event.preventDefault();
    if (busy || stale) return;
    const target = entry?.projectId ?? projectId;
    if (target === undefined || (!entry && !projects.some(project => project.id === target))) {
      error = 'Pilih Nama Project.'; return;
    }
    error = entryError(source, draft, file, Boolean(entry?.hasAttachment && !clearProof), Boolean(entry));
    if (error) return;
    busy = true; notice = '';
    try {
      await upload(entriesPath(String(target), entry?.id), entryBody(source, draft, file),
        entry ? 'PATCH' : 'POST', entry ? revision(entry) : undefined);
      if (lifetime.signal.aborted) return;
      closeModal();
      const refreshed = await load();
      if (!lifetime.signal.aborted) notice = refreshed
        ? (entry ? 'Data berhasil diperbarui.' : 'Data berhasil ditambahkan.')
        : 'Data disimpan, tetapi daftar belum dapat dimuat ulang.';
    } catch (cause) {
      if (!lifetime.signal.aborted) mutationError(cause, Boolean(entry));
    } finally { if (!lifetime.signal.aborted) busy = false; }
  }
  async function remove(entry: CashExpense) {
    if (busy || stale) return;
    busy = true; error = ''; notice = '';
    try {
      await api<void>(entryPath(entry), { method: 'DELETE', headers: revision(entry) });
      if (lifetime.signal.aborted) return;
      closeModal();
      const refreshed = await load();
      if (!lifetime.signal.aborted) notice = refreshed ? 'Data berhasil dihapus.' : 'Data dihapus, tetapi daftar belum dapat dimuat ulang.';
    } catch (cause) {
      if (!lifetime.signal.aborted) mutationError(cause, true);
    } finally { if (!lifetime.signal.aborted) busy = false; }
  }
</script>

<svelte:head><title>Pengeluaran KAS · Finance MyHIS</title></svelte:head>
<main class="cash-table-inbox cash-expenses" data-sveltekit-preload-data="off">
  <div class="inbox-top">
    <label class="inbox-search">
      <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="10.5" cy="10.5" r="5.5"/><path d="m15 15 5 5"/></svg>
      <input type="text" role="searchbox" aria-label="Search Pengeluaran KAS" placeholder="Search Pengeluaran KAS" bind:value={search} oninput={clearSelection} />
      {#if search}<button type="button" class="inbox-icon" aria-label="Clear Search" onclick={clearSearch}>×</button>{/if}
    </label>
  </div>
  {#if notice}<p role="status" class="inbox-note">{notice}</p>{/if}
  <div class="inbox-surface" class:with-detail={Boolean(detail)}>
    <section class="inbox-list" aria-labelledby="expense-title">
      <header class="inbox-toolbar">
        <div class="inbox-actions"><a href="/finance-app">Finance App</a><span aria-hidden="true">›</span><h1 id="expense-title">Pengeluaran KAS</h1></div>
        <div class="inbox-actions">
          <button type="button" class="inbox-primary" aria-haspopup="dialog" disabled={busy || loading || !!loadError} onclick={() => openForm()}><span aria-hidden="true">＋</span> Add</button>
          <button type="button" class="inbox-icon" class:active={filterCount > 0} aria-label="Filter" aria-haspopup="dialog" title="Filter" disabled={busy} onclick={openFilter}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 7h16M7 12h10m-7 5h4"/></svg>{#if filterCount}<small>{filterCount}</small>{/if}</button>
          <button type="button" class="inbox-icon" class:active={selecting} aria-label={selecting ? 'Cancel Selection' : 'Select Items'} aria-pressed={selecting} title={selecting ? 'Cancel Selection' : 'Select Items'} onclick={toggleSelection}><svg viewBox="0 0 24 24" aria-hidden="true"><rect x="4" y="4" width="16" height="16" rx="2"/><path d={selecting ? 'm8 8 8 8m0-8-8 8' : 'm8 12 3 3 5-6'}/></svg></button>
        </div>
      </header>
      {#if selecting}<p role="status" class="inbox-note">{selected.length} dipilih</p>{/if}
      {#if loadError}<div class="inbox-note"><p role="alert">{loadError}</p><button type="button" onclick={load}>Coba lagi</button></div>{/if}
      <!-- svelte-ignore a11y_no_noninteractive_tabindex (keyboard access to the scroll container) -->
      <div class="inbox-scroll" role="region" aria-label="Tabel pengeluaran, dapat digulir" tabindex="0">
        <table aria-label="Pengeluaran KAS" aria-busy={loading}>
          <colgroup>{#if selecting}<col class="inbox-narrow" />{/if}{#each expenseColumns as [key] (key)}<col class={'inbox-column-' + key} />{/each}<col class="inbox-narrow" /></colgroup>
          <thead><tr>
            {#if selecting}<th scope="col"><span class="inbox-sr">Pilih</span></th>{/if}
            {#each expenseColumns as [key, label] (key)}<th scope="col">{label}</th>{/each}
            <th scope="col"><span class="inbox-sr">Aksi bukti transaksi</span></th>
          </tr></thead>
          <tbody>
            {#each filtered as row (row.id)}
              {@const values = expenseValues(row)}
              <tr class:is-open={opened === row.id || selected.includes(row.id)}>
                {#if selecting}<td class="inbox-control"><input type="checkbox" checked={selected.includes(row.id)} aria-label={`Pilih transaksi ${row.id}`} onchange={() => pick(row.id)} /></td>{/if}
                {#each expenseColumns as [key] (key)}
                  <td title={values[key]}>{values[key]}{#if key === 'project' && !selecting}<button type="button" class="inbox-hit" id={`expense-row-${row.id}`} aria-label={`Lihat detail transaksi ${row.id}`} aria-expanded={opened === row.id} onclick={() => show(row.id)}></button>{/if}</td>
                {/each}
                <td class="inbox-control">{#if row.hasAttachment}<button type="button" class="inbox-icon" title="Open File (Bukti Transaksi)" aria-label={`Open File (Bukti Transaksi) ${row.id}`} onclick={() => openProof(row)}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 13.5 14 7.5a2 2 0 0 1 3 3l-7 7a4 4 0 0 1-6-6l8-8"/></svg></button>{/if}</td>
              </tr>
            {:else}
              {#if !loadError}<tr><td class="inbox-empty" colspan={expenseColumns.length + (selecting ? 2 : 1)}><span role="status">{loading ? 'Memuat pengeluaran…' : 'No items'}</span></td></tr>{/if}
            {/each}
          </tbody>
        </table>
      </div>
    </section>
    {#if detail}
      {@const row = detail}
      {@const values = expenseValues(row)}
      <aside class="inbox-detail" aria-labelledby="expense-detail-title">
        <header class="inbox-toolbar">
          <h2 id="expense-detail-title" tabindex="-1" bind:this={detailTitle}>{row.projectName || 'Detail transaksi'}</h2>
          <div class="inbox-actions">
            <button type="button" class="inbox-icon" aria-label="Prev" disabled={index <= 0} onclick={() => opened = filtered[index - 1]?.id}>‹</button>
            <button type="button" class="inbox-icon" aria-label="Next" disabled={index >= filtered.length - 1} onclick={() => opened = filtered[index + 1]?.id}>›</button>
            <button type="button" class="inbox-icon" aria-label="Close" onclick={closeDetail}>×</button>
          </div>
        </header>
        <div class="inbox-detail-body">
          <div class="inbox-actions expense-detail-actions">
            <button type="button" class="inbox-primary" aria-haspopup="dialog" disabled={busy || loading} onclick={() => openForm(row)}>Edit</button>
            <button type="button" aria-haspopup="dialog" disabled={busy || loading} onclick={() => openModal({ mode: 'delete', entry: row })}>Delete</button>
          </div>
          <dl>
            <div><dt>PIC ID</dt><dd>{values.picId}</dd></div>
            <div><dt>Nama PIC</dt><dd></dd></div>
            {#each [...expenseColumns.slice(0, 4), ['kind', 'Jenis'] as const, ...expenseColumns.slice(4)] as [key, label] (key)}<div><dt>{label}</dt><dd>{values[key]}</dd></div>{/each}
            <div><dt>Bukti Transaksi</dt><dd>{#if row.hasAttachment}<button type="button" onclick={() => openProof(row)}>Open File (Bukti Transaksi)</button>{/if}</dd></div>
            <div><dt>Checking</dt><dd></dd></div>
          </dl>
        </div>
      </aside>
    {/if}
  </div>

  <dialog bind:this={dialog} class:expense-form-dialog={modal?.mode === 'form'} aria-labelledby="expense-dialog-title" oncancel={event => { event.preventDefault(); cancelModal(); }}>
    {#if modal?.mode === 'filter' && kindDraft}
      <form onsubmit={applyKinds}>
        <header class="inbox-toolbar"><h2 id="expense-dialog-title">Jenis</h2><button type="button" class="inbox-icon" aria-label="Kembali ke filter" onclick={cancelModal}>×</button></header>
        <div class="inbox-fields">
          {#each expenseFilterOptions(rows, 'kind') as value (value)}
            <label>{value}<input type="checkbox" checked={kindDraft.includes(value)} onchange={event => toggleKind(value, event.currentTarget.checked)} /></label>
          {/each}
        </div>
        <footer class="inbox-toolbar"><button type="button" onclick={() => kindDraft = []}>Clear</button><button class="inbox-primary" type="submit">Done</button></footer>
      </form>
    {:else if modal?.mode === 'filter'}
      <form onsubmit={applyFilter}>
        <header class="inbox-toolbar"><h2 id="expense-dialog-title">Filter</h2><button type="button" class="inbox-icon" aria-label="Tutup filter" onclick={cancelModal}>×</button></header>
        <div class="inbox-fields">
          {#each expenseFilters as [key, label, type] (key)}
            {#if key === 'kind'}
              <div class="expense-filter-kind"><span>{label}</span><button type="button" aria-label="Jenis" onclick={() => kindDraft = [...(filterDraft.kind ?? [])]}>{filterDraft.kind?.join(', ') || 'Semua'}</button></div>
            {:else}<label>{label}
              {#if type === 'select'}
                <select value={filterDraft[key] ?? ''} onchange={event => filterDraft[key] = event.currentTarget.value}>
                  <option value="">Semua</option>
                  {#each expenseFilterOptions(rows, key) as value (value)}<option {value}>{value}</option>{/each}
                </select>
              {:else}<input type={type === 'date' ? 'date' : 'text'} inputmode={type === 'numeric' ? 'numeric' : undefined} value={filterDraft[key] ?? ''} oninput={event => filterDraft[key] = event.currentTarget.value} />{/if}
            </label>{/if}
          {/each}
        </div>
        <footer class="inbox-toolbar"><button type="button" onclick={() => filterDraft = {}}>Clear</button><button class="inbox-primary" type="submit">Done</button></footer>
      </form>
    {:else if modal?.mode === 'form'}
      {@const entry = modal.entry}
      <form onsubmit={event => save(event, entry)}>
        <header class="inbox-toolbar">
          <div class="inbox-actions"><button type="button" class="inbox-icon" aria-label="Close" disabled={busy} onclick={cancelModal}>×</button><h2 id="expense-dialog-title">{formTitle(source, '', 0, entry?.id)}</h2></div>
          <div class="inbox-actions"><button type="button" disabled={busy} onclick={cancelModal}>Cancel</button><button class="inbox-primary" type="submit" disabled={busy || stale || (!entry && projects.length === 0)}>Save</button></div>
        </header>
        {#if error}<p class="inbox-note" role="alert">{error}</p>{/if}
        {#if stale}<p class="inbox-note"><button type="button" onclick={reloadAfterConflict}>Muat ulang data</button></p>{/if}
        <fieldset class="inbox-fields expense-form-fields" disabled={busy || stale} aria-label="Data transaksi">
          {#each formFields(source, Boolean(entry), draft.kind) as { key, label, required } (key)}
            {#if key === 'kind'}
              <div class="expense-field" role="group" aria-labelledby="expense-kind-label">
                <span id="expense-kind-label">{label}</span>
                <div class="inbox-actions">{#each kinds as kind (kind)}<button type="button" aria-pressed={draft.kind === kind} class:inbox-primary={draft.kind === kind} onclick={() => draft.kind = kind}>{kindLabels[kind]}</button>{/each}</div>
              </div>
            {:else}
              <div class="expense-field">
                <label for={'expense-form-' + key}>{label}{#if required || key === 'uniqueId'} <span aria-hidden="true">*</span>{/if}</label>
                {#if key === 'uniqueId'}<input id="expense-form-uniqueId" readonly value={entry?.id ?? ''} />
                {:else if key === 'picId'}<input id="expense-form-picId" {required} maxlength="120" bind:value={draft.picId} />
                {:else if key === 'picName'}<input id="expense-form-picName" readonly value="" />
                {:else if key === 'projectName'}
                  {#if entry}<input id="expense-form-projectName" readonly value={entry.projectName} />
                  {:else}
                    <select id="expense-form-projectName" {required} disabled={projectsLoading || !!projectsError} bind:value={projectId}>
                      <option value={undefined}>Pilih proyek</option>
                      {#each projects as project (project.id)}<option value={project.id}>{project.name}</option>{/each}
                    </select>
                    {#if projectsLoading}<span role="status">Memuat proyek…</span>
                    {:else if projectsError}<span role="alert">{projectsError} <button type="button" onclick={loadProjects}>Coba lagi</button></span>
                    {:else if projects.length === 0}<span role="status">Belum ada proyek.</span>{/if}
                  {/if}
                {:else if key === 'date'}<input id="expense-form-date" type="date" {required} bind:value={draft.date} />
                {:else if key === 'sequence'}<input id="expense-form-sequence" type="number" min="1" max={maxSequence} step="1" {required} bind:value={draft.sequence} />
                {:else if key === 'month'}<input id="expense-form-month" readonly value={monthFor(draft.date)} />
                {:else if key === 'item'}
                  <select id="expense-form-item" {required} bind:value={draft.item}><option value="">Pilih item</option>{#each entryItems as item (item)}<option value={item}>{item}</option>{/each}</select>
                {:else if key === 'description'}<textarea id="expense-form-description" {required} maxlength="2000" rows="3" bind:value={draft.description}></textarea>
                {:else if key === 'amount'}<div class="expense-amount"><span aria-hidden="true">Rp</span><input id="expense-form-amount" type="text" inputmode="decimal" {required} bind:value={draft.amount} /></div>
                {:else if key === 'attachment'}
                  <input id="expense-form-attachment" type="file" accept={attachmentAccept} aria-required="true" onchange={chooseProof} />
                  {#if file}<div class="inbox-actions expense-proof"><span>{file.name}</span><button type="button" onclick={() => file = undefined}>Clear File</button></div>{/if}
                  {#if entry?.hasAttachment && !clearProof}
                    <div class="inbox-actions expense-proof">
                      <button type="button" onclick={() => openProof(entry)}>Buka bukti tersimpan</button>
                      {#if !file}<button type="button" onclick={() => clearProof = true}>Clear File</button>{/if}
                    </div>
                  {:else if clearProof}
                    <div class="inbox-actions expense-proof"><span>Bukti tersimpan tetap ada sampai pengganti disimpan.</span><button type="button" onclick={() => clearProof = false}>Urungkan</button></div>
                  {/if}
                {/if}
              </div>
            {/if}
          {/each}
        </fieldset>
      </form>
    {:else if modal?.mode === 'delete'}
      {@const entry = modal.entry}
      <header class="inbox-toolbar"><h2 id="expense-dialog-title">Hapus transaksi?</h2></header>
      <div class="inbox-fields">
        <p>Hapus transaksi #{entry.id} dari {entry.projectName}? Tindakan ini tidak dapat dibatalkan.</p>
        {#if error}<p role="alert">{error}</p>{/if}
      </div>
      <footer class="inbox-toolbar">
        <button type="button" disabled={busy} onclick={cancelModal}>Cancel</button>
        {#if stale}<button type="button" onclick={reloadAfterConflict}>Muat ulang data</button>
        {:else}<button type="button" disabled={busy} onclick={() => remove(entry)}>Delete</button>{/if}
      </footer>
    {/if}
  </dialog>
</main>

<style>
  .cash-expenses table { min-width: 65rem; }
  .cash-expenses .inbox-column-project { width: 13%; }
  .cash-expenses .inbox-column-month { width: 9%; }
  .cash-expenses .inbox-column-sequence { width: 13%; }
  .cash-expenses .inbox-column-date { width: 11%; }
  .cash-expenses .inbox-column-item { width: 17%; }
  .cash-expenses .inbox-column-amount { width: 13.5rem; }
  .expense-detail-actions { margin-bottom: .85rem; }
  .cash-expenses .expense-form-dialog { width: min(94vw, 35rem); }
  .cash-expenses .expense-form-fields { margin: 0; min-width: 0; border: 0; padding: .9rem; }
  .expense-field { display: grid; gap: .3rem; min-width: 0; font-size: .875rem; }
  .expense-filter-kind { display: grid; grid-template-columns: 1fr 1.4fr; gap: .5rem; align-items: center; font-size: .85rem; }
  .cash-expenses .expense-field label { display: block; }
  .expense-field textarea { min-width: 0; padding: .35rem .45rem; border: 1px solid #a9afb7; border-radius: 4px; resize: vertical; }
  .expense-field input[readonly] { background: #f3f4f6; }
  .expense-amount { display: flex; align-items: center; gap: .5rem; }
  .expense-amount input { flex: 1; }
  .expense-proof { flex-wrap: wrap; overflow-wrap: anywhere; }
</style>
