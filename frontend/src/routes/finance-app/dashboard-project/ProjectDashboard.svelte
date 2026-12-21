<script lang="ts">
  import GuestBack from '../GuestBack.svelte';
  import { page } from '$app/state';
  import { tick, untrack } from 'svelte';
  import { api, apiUrl, APIError, download, upload } from '$lib/api';
  import { projectLabel, type FinanceProject } from '$lib/finance-projects';
  import {
    attachmentAccept, recapEntry, balances, cents, entryBody, entryError, entryItems, entriesPath, formFields,
    formTitle, kindLabels, localDate, maxSequence, monthLabel, monthly, rupiah, type Draft, type Entry, type Source
  } from '$lib/finance-dashboard';
  import './projects.css';
  let { guestProject, initialEntries }: { guestProject?: FinanceProject; initialEntries?: Entry[] } = $props();
  const guest = $derived(!!guestProject);
  import './[id]/dashboard.css';

  const panels = [
    { key: 'rekap', title: 'Rekap Pengajuan KAS' }, { key: 'saldo', title: 'Saldo' },
    { key: 'keluar', title: 'Kas Keluar' }, { key: 'masuk', title: 'Kas Masuk' },
    { key: 'akumulasi', title: 'Akumulasi KAS' }
  ] as const;
  type Panel = typeof panels[number]['key'];
  type Chart = 'akumulasi' | 'rekap';
  type Deck = 'masuk' | 'keluar';
  const fields = [
    ['picId', 'PIC ID', 'text'], ['picName', 'Nama PIC', 'unavailable'],
    ['projectName', 'Nama Project', 'fixed'], ['date', 'Tanggal', 'date'],
    ['sequence', 'Pengajuan Ke-', 'number'], ['month', 'Bulan', 'month'],
    ['kind', 'Jenis', 'kind'], ['item', 'Item Pengeluaran', 'item'],
    ['description', 'Keterangan', 'text'], ['proof', 'Bukti Transaksi', 'proof']
  ] as const;
  type Filter = Partial<Record<typeof fields[number][0], string>>;
  type Modal = { mode: 'filter'; source: Source } | { mode: 'form'; source: Source; entry?: Entry }
    | { mode: 'detail'; entry: Entry } | { mode: 'delete'; entry: Entry } | { mode: 'proofs' };
  const contains = (value: string, query: string) => value.toLowerCase().includes(query.trim().toLowerCase());
  const unknownPic = 'Tidak diketahui';
  const blank = (kind: Draft['kind'] = ''): Draft => ({ kind, picId: '', date: '', sequence: undefined, item: '', description: '', amount: '' });

  let routeId = $derived(page.params.id ?? '');
  let project = $state<FinanceProject>();
  let dashboardTitle = $derived(project ? projectLabel(project) : 'Detail proyek');
  let entries = $state<Entry[]>([]);
  let readyId = $state(''), failed = $state(false), retry = $state(0);
  let search = $state(''), filters = $state<Partial<Record<Source, Filter>>>({});
  let expanded = $state<Panel>(), chartMonths = $state<Partial<Record<Chart, string>>>({});
  let balanceId = $state<number>();
  let selecting = $state<Deck>(), selectedIds = $state<number[]>([]);
  let dialog: HTMLDialogElement;
  let modal = $state<Modal>(), filterDraft = $state<Filter>({});
  let draft = $state<Draft>(blank()), original = '', file = $state<File>();
  let error = $state(''), busy = $state(false), notice = $state(''), downloadError = $state('');
  let stale = $state(false);

  let exportMonths = $derived([...new Set(entries.flatMap(entry => entry.approved_request
    ? [entry.date.slice(0, 7), entry.approved_request.date.slice(0, 7)] : [entry.date.slice(0, 7)]))].sort().reverse());
  let chosenMonth = $state(''), exporting = $state(false), exportError = $state('');
  let exportMonth = $derived(exportMonths.includes(chosenMonth) ? chosenMonth : exportMonths[0] ?? '');
  let ledgerSignal: AbortSignal;

  async function exportExcel() {
    const signal = ledgerSignal, id = routeId, month = exportMonth;
    if (guest || !project || readyId !== id || !month || exporting || signal.aborted) return;
    exporting = true; exportError = '';
    try {
      const { exportDashboardMonth } = await import('$lib/finance-dashboard-export');
      if (signal.aborted || guest || routeId !== id || readyId !== id || !exportMonths.includes(month)) return;
      await exportDashboardMonth(project, entries, month);
    } catch {
      if (!signal.aborted && routeId === id) exportError = 'Ekspor Excel gagal. Silakan coba lagi.';
    } finally {
      if (!signal.aborted) exporting = false;
    }
  }

  function reset() {
    search = ''; filters = {}; expanded = undefined; chartMonths = {}; balanceId = undefined;
    selecting = undefined; selectedIds = [];
  }

  $effect(() => {
    const id = routeId;
    const attempt = retry;
    const controller = new AbortController();
    ledgerSignal = controller.signal;
    chosenMonth = ''; exporting = false; exportError = '';
    untrack(() => { reset(); closeModal(); busy = false; notice = ''; downloadError = ''; });
    if (guestProject && initialEntries && attempt === 0) {
      project = guestProject; entries = initialEntries; readyId = id; failed = false;
      return () => controller.abort();
    }
    project = undefined; entries = []; readyId = ''; failed = false;
    Promise.all([
      guestProject ? { project: guestProject } : api<{ project: FinanceProject }>(`/finance/projects/${encodeURIComponent(id)}`, { signal: controller.signal }),
      api<{ entries: Entry[] }>(entriesPath(id, undefined, guest), { signal: controller.signal })
    ]).then(([info, data]) => {
      if (controller.signal.aborted) return;
      project = info.project; entries = data.entries; readyId = id;
    }).catch(() => { if (!controller.signal.aborted) failed = true; });
    return () => controller.abort();
  });

  function filtered(entry: Entry, filter?: Filter) {
    if (!filter) return true;
    const month = entry.date.slice(0, 7);
    return (!filter.picId || contains(entry.picId, filter.picId)) && (!filter.date || entry.date === filter.date)
      && (!filter.sequence || entry.sequence === Number(filter.sequence)) && (!filter.month || month === filter.month)
      && (!filter.kind || entry.kind === filter.kind) && (!filter.item || entry.item === filter.item)
      && (!filter.description || contains(entry.description, filter.description))
      && (!filter.proof || entry.hasAttachment === (filter.proof === 'yes'));
  }

  function matchesSearch(entry: Entry) { return [project?.name ?? '', entry.picId, entry.description, entry.item,
    entry.date, entry.amount, entry.sequence.toString(), kindLabels[entry.kind], entry.approved_request?.decision_note ?? ''].some(value => contains(value, search)); }
  let searched = $derived(entries.filter(matchesSearch));
  let groups = $derived({
    akumulasi: monthly(searched.filter(entry => filtered(entry, filters.akumulasi)), 'akumulasi'),
    rekap: monthly(entries.filter(entry => matchesSearch(recapEntry(entry)) && filtered(recapEntry(entry), filters.rekap)), 'rekap'),
    masuk: monthly(searched.filter(entry => filtered(entry, filters.masuk)), 'masuk'),
    keluar: monthly(searched.filter(entry => filtered(entry, filters.keluar)), 'keluar')
  });
  let running = $derived(balances(entries));
  let visibleBalances = $derived.by(() => {
    const ids = new Set(searched.map(entry => entry.id));
    return running.filter(row => ids.has(row.entry.id));
  });
  let recordIndex = $derived(visibleBalances.findIndex(row => row.entry.id === balanceId));
  let currentIndex = $derived(recordIndex < 0 ? visibleBalances.length - 1 : recordIndex);
  let currentBalance = $derived(visibleBalances[currentIndex]);
  let activeCount = $derived(Object.values(filters).some(filter => Object.values(filter).some(Boolean)));
  let preview = $derived.by(() => {
    if (modal?.mode !== 'form' || !draft.date || !draft.kind) return null;
    const current = modal.entry;
    const month = draft.date.slice(0, 7);
    const amount = /^\d{1,16}(?:\.\d{1,2})?$/.test(draft.amount) ? draft.amount : '0';
    const candidate: Entry = { ...draft, kind: draft.kind, sequence: draft.sequence ?? 1, amount,
      id: current?.id ?? Number.MAX_SAFE_INTEGER, revision: current?.revision ?? 1, hasAttachment: Boolean(file || current?.hasAttachment) };
    const projected = [...entries.filter(entry => entry.id !== candidate.id), candidate];
    return {
      total: monthly(projected, modal.source).find(group => group.month === month)?.total ?? 0n,
      balance: balances(projected).find(row => row.entry.id === candidate.id)?.total ?? 0n
    };
  });

  let proofRange = $state(''), zipRequested = $state(false);
  const proofs = $derived.by(() => {
    if (modal?.mode !== 'proofs') return;
    const range = proofRange.trim();
    if (!/^\d+(-\d+)?$/.test(range)) return;
    const [first, last = first] = range.split('-').map(Number);
    if (first < 1 || last < first || last > maxSequence) return;
    const numbers = entries.filter(e => e.kind === 'out' && e.hasAttachment && e.sequence >= first && e.sequence <= last)
      .map(e => e.sequence).sort((a, b) => a - b);
    const missing: string[] = [];
    let next = first;
    for (const n of [...numbers, last + 1]) {
      if (n > next) missing.push(n === next + 1 ? String(next) : `${next}-${n - 1}`);
      next = n + 1;
    }
    return { range, count: numbers.length, missing: missing.join(', ') };
  });

  async function exportProofs(event: SubmitEvent) {
    event.preventDefault();
    if (busy || zipRequested || !proofs?.count) return;
    const signal = ledgerSignal;
    const path = `${entriesPath(routeId, undefined, guest)}/export-proofs?range=${proofs.range}`;
    busy = true; error = ''; notice = '';
    try {
      if (proofs.count > 1 || proofs.range.includes('-')) {
        // Let the browser stream ZIPs directly to disk.
        const link = document.createElement('a');
        link.href = apiUrl + path;
        link.download = '';
        link.target = '_blank';
        link.rel = 'noopener';
        link.click();
        zipRequested = true;
        return;
      }
      await download(path);
      if (!signal.aborted) closeModal();
    } catch {
      if (!signal.aborted) error = 'Gagal mengunduh bukti. Muat ulang dashboard dan coba lagi.';
    } finally {
      if (!signal.aborted) busy = false;
    }
  }

  async function showModal(next: Modal) {
    error = ''; stale = false; modal = next;
    await tick();
    if (modal === undefined || !dialog?.isConnected) return;
    if (!dialog.open) dialog.showModal();
    else dialog.querySelector<HTMLElement>('h2')?.focus();
  }

  function openForm(source: Source, entry?: Entry) {
    draft = entry ? { kind: entry.kind, picId: entry.picId, date: entry.date, sequence: entry.sequence,
      item: entry.item, description: entry.description, amount: entry.amount }
      : { ...blank(source === 'keluar' ? 'out' : source === 'masuk' ? 'in' : source === 'rekap' ? 'request' : ''), date: localDate() };
    original = JSON.stringify(draft); file = undefined;
    void showModal({ mode: 'form', source, entry });
  }

  function closeModal() { dialog?.close(); modal = undefined; error = ''; stale = false; file = undefined; }
  function cancelModal() {
    if (busy) return;
    if (modal?.mode === 'form' && (file || JSON.stringify(draft) !== original)
      && !window.confirm('Buang perubahan? Perubahan yang belum disimpan akan hilang.')) return;
    closeModal();
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (busy || stale || modal?.mode !== 'form') return;
    const { source, entry } = modal;
    const input = { ...draft, item: draft.kind === 'in' ? '' : draft.item };
    error = entryError(source, input, file, entry?.hasAttachment, Boolean(entry));
    if (error) return;
    const id = routeId;
    busy = true; notice = '';
    try {
      const result = await upload<{ entry: Entry }>(entriesPath(id, entry?.id, guest), entryBody(source, input, file),
        entry ? 'PATCH' : 'POST', entry ? { 'If-Match': `"${entry.revision}"` } : undefined);
      if (routeId !== id || readyId !== id) return;
      entries = [...entries.filter(row => row.id !== result.entry.id), result.entry];
      if (result.entry.kind !== 'request') balanceId = result.entry.id;
      notice = entry ? 'Data berhasil diperbarui.' : 'Data berhasil ditambahkan.';
      closeModal();
    } catch (cause) {
      if (routeId === id) entryFailure(cause, Boolean(entry), 'Data tidak dapat disimpan.');
    } finally { if (routeId === id) busy = false; }
  }

  async function remove() {
    if (busy || stale || modal?.mode !== 'delete') return;
    const id = routeId, target = modal.entry;
    busy = true; notice = ''; error = '';
    try {
      await api<void>(entriesPath(id, target.id, guest), { method: 'DELETE', headers: { 'If-Match': `"${target.revision}"` } });
      if (routeId !== id || readyId !== id) return;
      entries = entries.filter(entry => entry.id !== target.id);
      selectedIds = selectedIds.filter(selected => selected !== target.id);
      notice = 'Data berhasil dihapus.'; closeModal();
    } catch (cause) {
      if (routeId === id) entryFailure(cause, true, 'Data tidak dapat dihapus.');
    } finally { if (routeId === id) busy = false; }
  }

  function entryFailure(cause: unknown, existing: boolean, fallback: string) {
    stale = existing && cause instanceof APIError && (cause.status === 412 || cause.status === 404);
    error = stale ? 'Transaksi sudah berubah atau dihapus. Muat ulang dashboard sebelum melanjutkan.'
      : cause instanceof Error ? cause.message : fallback;
  }

  async function openProof(entry: Entry) {
    const id = routeId;
    downloadError = ''; error = '';
    try { await download(`${entriesPath(id, entry.id, guest)}/attachment`, `lampiran-${entry.id}`); }
    catch (cause) {
      if (routeId !== id) return;
      const message = cause instanceof Error ? cause.message : 'Lampiran tidak dapat dibuka.';
      if (dialog?.open) error = message;
      else downloadError = message;
    }
  }

  function openFilter(source: Source) {
    filterDraft = { ...filters[source] }; void showModal({ mode: 'filter', source });
  }
  function applyFilter(event: SubmitEvent) {
    event.preventDefault();
    if (modal?.mode !== 'filter') return;
    filters[modal.source] = { ...filterDraft }; chartMonths = {}; selectedIds = [];
    closeModal();
  }
  function pickFile(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    if (input.files?.[0]) file = input.files[0];
    input.value = '';
  }
  function toggleSelect(panel: Deck) {
    selecting = selecting === panel ? undefined : panel; selectedIds = [];
  }
  function toggleEntry(id: number) {
    selectedIds = selectedIds.includes(id) ? selectedIds.filter(value => value !== id) : [...selectedIds, id];
  }
  function editSource(entry: Entry) {
    return entry.kind === 'in' ? 'masuk' : entry.kind === 'out' ? 'keluar' : 'rekap';
  }
</script>

<svelte:head><title>{dashboardTitle} | Finance App</title></svelte:head>
<main class="dashboard-page project-page finance-ledger" data-sveltekit-preload-data="off">
  {#if guest}
    <GuestBack projectId={routeId} />
  {:else}
    <a href="/finance-app/dashboard-project">← Dashboard Project</a>
  {/if}
  <header class="ledger-heading">
    <h1>{dashboardTitle}</h1>
    {#if project && readyId === routeId}
      {#if !guest}
        <label>Bulan ekspor
          <select value={exportMonth} disabled={!exportMonth || exporting} onchange={(event) => { chosenMonth = event.currentTarget.value; exportError = ''; }}>
            {#each exportMonths as month (month)}<option value={month}>{monthLabel(month)}</option>
            {:else}<option value="">Belum ada transaksi</option>{/each}
          </select>
        </label>
        <button type="button" disabled={!exportMonth || exporting} onclick={exportExcel}>{exporting ? 'Mengekspor…' : 'Ekspor Excel (.xlsx)'}</button>
        {#if exportError}<p class="ledger-error" role="alert">{exportError}</p>{/if}
      {/if}
      <label>Cari transaksi <input type="search" bind:value={search} oninput={() => { selectedIds = []; chartMonths = {}; }} /></label>
      <button type="button" onclick={reset} disabled={!activeCount && !search && !expanded && !selecting && !balanceId && !Object.values(chartMonths).some(Boolean)}>Reset Dashboard</button>
    {/if}
  </header>
  {#if failed}<p role="alert">Proyek atau data kas tidak dapat dimuat.</p><button onclick={() => retry++}>Coba lagi</button>
  {:else if !project || readyId !== routeId}<p role="status">Memuat proyek…</p>
  {:else}
    {#if !guest}{#await import('./GuestAccess.svelte') then { default: GuestAccess }}{#key routeId}<GuestAccess projectId={routeId} />{/key}{/await}{/if}
    <p class="ledger-rule">Aturan MyHIS sementara, menunggu konfirmasi editor: Akumulasi menjumlahkan kas masuk dan keluar (bruto); Saldo adalah kas masuk dikurangi kas keluar sampai transaksi terpilih; Rekap memuat pengajuan internal dan pengajuan tamu yang sudah disetujui.</p>
    {#if notice}<p role="status">{notice}</p>{/if}
    {#if downloadError}<p class="ledger-error" role="alert">{downloadError}</p>{/if}
    <div class="ledger-grid" class:expanded={Boolean(expanded)}>
      {#each panels as { key, title } (key)}
        <section class:wide={key === 'akumulasi'} class:compact={key === 'rekap' || key === 'saldo'} hidden={Boolean(expanded && expanded !== key)} aria-labelledby={`title-${key}`}>
          <div class="panel-heading">
            <h2 id={`title-${key}`}>{project.id}. {title} {project.name}</h2>
            <div class="panel-actions">
              {#if key === 'saldo'}
                <button class="danger" type="button" disabled={!currentBalance || Boolean(currentBalance.entry.approved_request)} onclick={() => currentBalance && showModal({ mode: 'delete', entry: currentBalance.entry })}>Delete</button>
                <button class="primary" type="button" disabled={!currentBalance || Boolean(currentBalance.entry.approved_request)} onclick={() => currentBalance && openForm('akumulasi', currentBalance.entry)}>Edit</button>
                <button type="button" disabled={currentIndex <= 0} onclick={() => balanceId = visibleBalances[currentIndex - 1]?.entry.id}>Prev</button>
                <button type="button" disabled={currentIndex < 0 || currentIndex >= visibleBalances.length - 1} onclick={() => balanceId = visibleBalances[currentIndex + 1]?.entry.id}>Next</button>
              {:else}
                <button class="primary" type="button" onclick={() => openForm(key)}>+ Add</button>
                <button type="button" class:active={Object.values(filters[key] ?? {}).some(Boolean)} onclick={() => openFilter(key)}>Filter{Object.values(filters[key] ?? {}).some(Boolean) ? ' (aktif)' : ''}</button>
                {#if key === 'masuk' || key === 'keluar'}
                  <button type="button" aria-pressed={selecting === key} onclick={() => toggleSelect(key)}>Select Items</button>
                {/if}
                {#if key === 'keluar'}
                  <button type="button" onclick={() => { proofRange = ''; zipRequested = false; void showModal({ mode: 'proofs' }); }}>↓ Export Bukti</button>
                {/if}
              {/if}
              <button type="button" aria-expanded={expanded === key} onclick={() => expanded = expanded === key ? undefined : key}>{expanded === key ? 'Kecilkan' : 'Expand'}</button>
            </div>
          </div>
          <div class="panel-content">
            {#if key === 'saldo'}
              {#if currentBalance}
                <dl class="ledger-detail" aria-live="polite">
                  <div><dt>Saldo (Rp)</dt><dd class="strong-value">{rupiah(currentBalance.total)}</dd></div>
                  <div><dt>Nama Project</dt><dd>{project.name}</dd></div>
                  <div><dt>Bulan</dt><dd>{monthLabel(currentBalance.entry.date.slice(0, 7))}</dd></div>
                </dl>
                <small>Transaksi {currentIndex + 1} dari {visibleBalances.length}</small>
              {:else}<p>Tidak ada transaksi untuk menampilkan saldo.</p>{/if}
            {:else if key === 'akumulasi' || key === 'rekap'}
              {@const max = groups[key].reduce((value, group) => group.total > value ? group.total : value, 0n)}
              {#if key === 'rekap'}<p>{groups.rekap.reduce((n, group) => n + group.entries.length, 0)} pengajuan · {rupiah(groups.rekap.reduce((sum, group) => sum + group.total, 0n))}</p>{/if}
              <figure class:green={key === 'akumulasi'}>
                <figcaption><span class="legend-dot" aria-hidden="true"></span> SUM Nominal</figcaption>
                {#if groups[key].length}
                  <ul class="bars" aria-label="Total nominal per bulan">
                    {#each groups[key] as group (group.month)}
                      <li>
                        <button type="button" aria-pressed={chartMonths[key] === group.month} aria-label={`${monthLabel(group.month)}: ${rupiah(group.total)}`} onclick={() => chartMonths[key] = chartMonths[key] === group.month ? undefined : group.month}>
                          <span class="bar-space" aria-hidden="true"><span class="bar" style:height={`${max > 0n ? Number(group.total * 10000n / max) / 100 : 0}%`}></span></span>
                          <span>{monthLabel(group.month)}</span>
                        </button>
                      </li>
                    {/each}
                  </ul>
                {:else}<p>{key === 'rekap' ? 'Tidak ada pengajuan yang cocok.' : 'Tidak ada transaksi yang cocok.'}</p>{/if}
                <small>Bulan</small>
              </figure>
              {#each groups[key].filter(group => group.month === chartMonths[key]) as group (group.month)}
                <h3>{monthLabel(group.month)} · {rupiah(group.total)}{key === 'rekap' ? ` · ${group.entries.length} pengajuan` : ''}</h3>
                <ul class="deck-rows">
                  {#each group.entries as entry (entry.id)}
                    <li>{@render recordRow(entry, entry.description || entry.item || kindLabels[entry.kind], false)}</li>
                  {/each}
                </ul>
              {/each}
            {:else}
              {#if selecting === key}
                <div class="panel-actions selection-actions">
                  <span role="status">{selectedIds.length} dipilih</span>
                  <button type="button" disabled={!selectedIds.length} onclick={() => selectedIds = []}>Kosongkan pilihan</button>
                </div>
              {/if}
              {#each groups[key].slice().reverse() as group (group.month)}
                <h3 class="group-title"><span>{monthLabel(group.month)}</span><span>{search.trim() || Object.values(filters[key] ?? {}).some(Boolean) ? 'Hasil filter: ' : ''}{rupiah(group.total)}</span></h3>
                <ul class="deck-rows">
                  {#each group.entries.slice().reverse() as entry (entry.id)}
                    <li>{@render recordRow(entry, key === 'masuk' ? project.name : entry.description, selecting === key)}</li>
                  {/each}
                </ul>
              {:else}<p>Tidak ada transaksi yang cocok.</p>{/each}
            {/if}
          </div>
        </section>
      {/each}
    </div>
  {/if}

  {#snippet recordRow(entry: Entry, title: string, checkbox: boolean)}
    {#if checkbox}
      <input class="entry-check" type="checkbox" aria-label={`Pilih transaksi ${entry.id}: ${title}`} checked={selectedIds.includes(entry.id)} onchange={() => toggleEntry(entry.id)} />
    {/if}
    <button class="entry-row" type="button" onclick={() => showModal({ mode: 'detail', entry })}>
      <span><strong>{title}</strong><small>{entry.date}</small></span><strong>{rupiah(cents(entry.amount))}</strong>
    </button>
    {#if entry.hasAttachment}<button type="button" onclick={() => openProof(entry)} aria-label={`${entry.kind === 'request' ? 'Buka lampiran' : 'Buka bukti transaksi'} ${entry.id}`}>{entry.kind === 'request' ? 'Lampiran' : 'Bukti'}</button>{/if}
  {/snippet}

  <dialog bind:this={dialog} aria-labelledby="ledger-modal-title" oncancel={(event) => { event.preventDefault(); cancelModal(); }}>
    {#if modal && project}
      {#if modal.mode === 'proofs'}
        <div class="panel-actions">
          <h2 id="ledger-modal-title">↓ Export Bukti</h2>
          <button type="button" style="margin-left:auto" aria-label="Tutup" disabled={busy} onclick={cancelModal}>×</button>
        </div>
        <form onsubmit={exportProofs}>
          <label><span>Export pengajuan berapa?</span>
            <input type="text" placeholder="Contoh: 1 atau 1-14" bind:value={proofRange} disabled={busy} required
              oninput={() => { zipRequested = false; error = ''; }} />
          </label>
          <small>Masukkan satu nomor atau rentang nomor pengajuan.</small>
          <div role="status">
            {#if proofs?.count}
              <p>{proofs.count} bukti ditemukan.</p>
              {#if proofs.missing}<p>Nomor tidak ditemukan: {proofs.missing}</p>{/if}
              {#if zipRequested}<p>Permintaan ZIP dikirim. Periksa progres di daftar unduhan browser.</p>{/if}
            {:else if proofRange}
              <p class="ledger-error">{proofs ? 'Bukti tidak ditemukan.' : 'Masukkan nomor positif atau rentang berurutan, misalnya 1-14.'}</p>
            {/if}
          </div>
          {#if error}<p class="ledger-error" role="alert">{error}</p>{/if}
          <div class="project-actions">
            <button type="button" disabled={busy} onclick={cancelModal}>{zipRequested ? 'Tutup' : 'Batal'}</button>
            <button class="primary" type="submit" disabled={busy || zipRequested || !proofs?.count}>{busy ? 'Mengunduh…' : '↓ Unduh'}</button>
          </div>
        </form>
      {:else if modal.mode === 'form'}
        {@const source = modal.source}
        {@const existing = modal.entry}
        <h2 id="ledger-modal-title" tabindex="-1">{formTitle(source, project.name, project.id, existing?.id)}</h2>
        <form onsubmit={save}>
          {#each formFields(source, Boolean(existing), draft.kind) as field (field.key)}
            {@const caption = field.key === 'balance' ? `Saldo ${project.name}` : field.label}
            {#if field.key === 'kind'}
              <fieldset class="kind-control"><legend>{caption}</legend>
                {#each ['in', 'out'] as const as kind (kind)}
                  <button type="button" aria-pressed={draft.kind === kind} onclick={() => draft.kind = kind}>{kindLabels[kind]}</button>
                {/each}
              </fieldset>
            {:else if field.key === 'attachment'}
              <div class="proof-inputs">
                <label><span>{caption}{field.required ? ' *' : ''}</span><input type="file" name="attachment" accept={attachmentAccept} onchange={pickFile} /></label>
                <label><span>Ambil foto</span><input type="file" name="camera" accept="image/jpeg,image/png" capture="environment" onchange={pickFile} /></label>
                <small>PDF, PNG, atau JPEG · maks. 2 MiB.</small>
                {#if file}<p>{file.name} <button type="button" onclick={() => file = undefined}>Batal pilih file</button></p>{/if}
                {#if existing?.hasAttachment}
                  <p>{file ? 'File lama akan diganti.' : 'File tersimpan tetap digunakan jika tidak diganti.'} <button type="button" onclick={() => openProof(existing)}>Buka file tersimpan</button></p>
                {/if}
              </div>
            {:else}
              <label><span>{caption}{field.required ? ' *' : ''}</span>
                {#if field.key === 'picId'}<input name="picId" bind:value={draft.picId} required />
                {:else if field.key === 'date'}<input name="date" type="date" bind:value={draft.date} required />
                {:else if field.key === 'sequence'}<input name="sequence" type="number" min="1" max={maxSequence} step="1" bind:value={draft.sequence} required />
                {:else if field.key === 'item'}<input name="item" list="project-entry-items" bind:value={draft.item} required />
                {:else if field.key === 'description'}<textarea name="description" rows="2" bind:value={draft.description} required={field.required}></textarea>
                {:else if field.key === 'amount'}<input name="amount" type="number" step="any" inputmode="decimal" value={draft.amount} oninput={(event) => draft.amount = event.currentTarget.value} required />
                {:else}
                  <input disabled value={field.key === 'picName' ? unknownPic : field.key === 'projectName' ? project.name
                    : field.key === 'month' ? monthLabel(draft.date.slice(0, 7))
                    : preview ? rupiah(field.key === 'total' ? preview.total : preview.balance) : ''} />
                {/if}
              </label>
            {/if}
          {/each}
          <datalist id="project-entry-items">{#each entryItems as item (item)}<option value={item}></option>{/each}</datalist>
          {#if error}<p class="ledger-error" role="alert">{error}</p>{/if}
          <div class="project-actions"><button type="button" disabled={busy} onclick={cancelModal}>Cancel</button>{#if stale}<button class="primary" type="button" onclick={() => { if (window.confirm('Muat ulang dan buang draf ini?')) retry++; }}>Muat ulang dashboard</button>{:else}<button class="primary" type="submit" disabled={busy}>{busy ? 'Menyimpan…' : 'Save'}</button>{/if}</div>
        </form>
      {:else if modal.mode === 'detail'}
        {@const entry = modal.entry}
        {@const source = editSource(entry)}
        {@const transaction = entry.kind !== 'request'}
        {@const month = entry.date.slice(0, 7)}
        <h2 id="ledger-modal-title" tabindex="-1">{!transaction && entry.approved_request ? 'Pengajuan tamu disetujui' : kindLabels[entry.kind]} {project.name} · #{!transaction && entry.approved_request ? entry.approved_request.id : entry.id}</h2>
        <dl class="ledger-detail">
          <div><dt>{transaction ? 'Nama PIC' : 'PIC ID'}</dt><dd>{transaction ? unknownPic : entry.picId}</dd></div>
          <div><dt>Nama Project</dt><dd>{project.name}</dd></div>
          <div><dt>Tanggal</dt><dd>{entry.date}</dd></div>
          <div><dt>Pengajuan Ke-</dt><dd>{entry.sequence}</dd></div>
          <div><dt>Bulan</dt><dd>{monthLabel(month)}</dd></div>
          {#if entry.kind !== 'in'}<div><dt>{transaction ? 'Item Pengeluaran' : 'Item Kebutuhan'}</dt><dd>{entry.item || '—'}</dd></div>
          {:else}<div><dt>Jenis</dt><dd>{kindLabels.in}</dd></div>{/if}
          <div><dt>Keterangan</dt><dd>{entry.description || '—'}</dd></div>
          {#if !transaction && entry.approved_request}<div><dt>Catatan keputusan</dt><dd>{entry.approved_request.decision_note || '—'}</dd></div>{/if}
          <div><dt>{!transaction && entry.approved_request ? 'Nominal disetujui' : 'Nominal'}</dt><dd>{rupiah(cents(entry.amount))}</dd></div>
          <div><dt>{transaction ? 'Bukti Transaksi' : 'Lampiran'}</dt><dd>{#if entry.hasAttachment}<button type="button" onclick={() => openProof(entry)}>Buka file</button>{:else}—{/if}</dd></div>
          {#if transaction}
            <div><dt>Total {kindLabels[entry.kind]} bulan ini (tanpa filter)</dt><dd>{rupiah(monthly(entries, source).find(group => group.month === month)?.total ?? 0n)}</dd></div>
            <div><dt>Saldo {project.name}</dt><dd>{rupiah(running.find(row => row.entry.id === entry.id)?.total ?? 0n)}</dd></div>
          {/if}
        </dl>
        {#if error}<p class="ledger-error" role="alert">{error}</p>{/if}
        <div class="project-actions"><button type="button" onclick={closeModal}>Tutup</button>{#if !entry.approved_request}<button class="danger" type="button" onclick={() => showModal({ mode: 'delete', entry })}>Delete</button><button class="primary" type="button" onclick={() => openForm(source, entry)}>Edit</button>{/if}</div>
      {:else if modal.mode === 'delete'}
        <h2 id="ledger-modal-title" tabindex="-1">Hapus data kas?</h2>
        <p>Data #{modal.entry.id} akan dihapus dari {project.name}. Tindakan ini tidak dapat dibatalkan. Konfirmasi ini mengikuti aturan MyHIS.</p>
        {#if error}<p class="ledger-error" role="alert">{error}</p>{/if}
        <div class="project-actions"><button type="button" disabled={busy} onclick={cancelModal}>Batal</button>{#if stale}<button class="primary" type="button" onclick={() => retry++}>Muat ulang dashboard</button>{:else}<button class="danger" type="button" disabled={busy} onclick={remove}>{busy ? 'Menghapus…' : 'Hapus'}</button>{/if}</div>
      {:else}
        {@const source = modal.source}
        <h2 id="ledger-modal-title" tabindex="-1">Filter {panels.find(panel => panel.key === source)?.title} {project.name}</h2>
        <form onsubmit={applyFilter}>
          {#each fields as [key, caption, type] (key)}
            {#if !(source === 'masuk' && key === 'item')}
              <label><span>{source === 'rekap' && key === 'item' ? 'Item Kebutuhan' : source === 'rekap' && key === 'proof' ? 'Lampiran' : caption}</span>
                {#if type === 'unavailable'}<input disabled value={unknownPic} />
                {:else if type === 'fixed'}<input disabled value={project.name} />
                {:else if type === 'kind'}<select bind:value={filterDraft.kind}><option value="">Semua</option>{#each Object.entries(kindLabels) as [kind, label] (kind)}{#if source === 'akumulasi' ? kind !== 'request' : kind === (source === 'masuk' ? 'in' : source === 'keluar' ? 'out' : 'request')}<option value={kind}>{label}</option>{/if}{/each}</select>
                {:else if type === 'item'}<select bind:value={filterDraft.item}><option value="">Semua</option>{#each entryItems as item (item)}<option value={item}>{item}</option>{/each}</select>
                {:else if type === 'proof'}<select bind:value={filterDraft.proof}><option value="">Semua</option><option value="yes">Ada</option><option value="no">Tidak ada</option></select>
                {:else if type === 'number'}<input type="number" min="1" value={filterDraft[key] ?? ''} oninput={(event) => filterDraft[key] = event.currentTarget.value} />
                {:else}<input type={type} bind:value={filterDraft[key]} />{/if}
              </label>
            {/if}
          {/each}
          <div class="project-actions"><button type="button" onclick={() => filterDraft = {}}>Reset filter</button><button type="button" onclick={cancelModal}>Batal</button><button class="primary" type="submit">Terapkan</button></div>
        </form>
      {/if}
    {/if}
  </dialog>
</main>
