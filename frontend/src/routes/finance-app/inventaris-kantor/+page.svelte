<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { beforeNavigate } from '$app/navigation';
  import { api, APIError, apiUrl, upload } from '$lib/api';
  import { categoryCounts, categoryRail, groupInventory, inventoryBody, inventoryCategories, inventoryError, inventoryPath,
    inventoryPhotoAccept, inventoryRevision, matchInventory, photoError, type InventoryCategory, type InventoryDraft,
    type InventoryFilter, type InventoryItem } from '$lib/finance-inventory';
  import type { FinanceProject } from '$lib/finance-projects';
  import '../pengajuan-kas/inbox.css';

  let items = $state<InventoryItem[]>([]);
  let search = $state(''), category = $state<InventoryCategory | ''>('');
  let filters = $state<InventoryFilter>({}), filterDraft = $state<InventoryFilter>({});
  let loading = $state(true), loadError = $state('');
  let filterDialog: HTMLDialogElement;
  let lifetime: AbortController;
  let opened = $state<number>();
  let detailTitle = $state<HTMLHeadingElement>();
  let mutationDialog: HTMLDialogElement;
  let cameraInput = $state<HTMLInputElement>();
  let modal = $state<{ mode: 'form'; item?: InventoryItem } | { mode: 'delete'; item: InventoryItem }>();
  let draft = $state<InventoryDraft>(blankDraft());
  let original = '';
  let file = $state<File>();
  let preview = $state('');
  let fileError = $state(''), error = $state(''), notice = $state(''), busy = $state(false), stale = $state(false);
  let projects = $state<FinanceProject[]>([]), projectsLoading = $state(false), projectsError = $state('');

  let matching = $derived(items.filter(item => matchInventory(item, search, filters)));
  let counts = $derived(categoryCounts(matching));
  let groups = $derived(groupInventory(matching.filter(item => !category || item.category === category)));
  let projectsInGallery = $derived(groupInventory(items));
  let filterCount = $derived(Object.values(filters).filter(value => value?.trim()).length);

  let galleryOrder = $derived(groups.flatMap(group => group.items));
  let index = $derived(galleryOrder.findIndex(item => item.id === opened));
  let detail = $derived(galleryOrder[index]);
  const itemPath = (item: InventoryItem) => `${inventoryPath}/${item.id}`;
  const photoUrl = (item: InventoryItem) => `${apiUrl}${itemPath(item)}/photo?revision=${item.revision}`;
  const discardPrompt = 'Discard changes? Perubahan yang belum disimpan akan hilang.';

  $effect(() => {
    const url = file ? URL.createObjectURL(file) : '';
    preview = url;
    return () => { if (url) URL.revokeObjectURL(url); };
  });

  beforeNavigate(({ cancel, willUnload }) => {
    if (busy || (dirty() && (willUnload || !window.confirm(discardPrompt)))) cancel();
  });

  onMount(() => {
    lifetime = new AbortController();
    void loadItems();
    return () => lifetime.abort();
  });

  async function loadItems() {
    loading = true; loadError = '';
    try {
      const data = await api<{ items: InventoryItem[] }>(inventoryPath, { cache: 'no-store', signal: lifetime.signal });
      if (!lifetime.signal.aborted) items = data.items;
      return true;
    } catch {
      if (!lifetime.signal.aborted) {
        items = []; loadError = 'Inventaris tidak dapat dimuat. Periksa akses atau coba lagi.';
      }
      return false;
    } finally { if (!lifetime.signal.aborted) loading = false; }
  }

  async function openFilter() {
    filterDraft = { ...filters, category };
    await tick();
    if (filterDialog.isConnected && !filterDialog.open) filterDialog.showModal();
  }

  function applyFilters(event: SubmitEvent) {
    event.preventDefault();
    const { category: nextCategory, ...nextFilters } = filterDraft;
    filters = nextFilters;
    chooseCategory((nextCategory || '') as InventoryCategory | '');
    filterDialog.close();
  }

  function chooseCategory(value: InventoryCategory | '') { category = value; opened = undefined; }

  async function openDetail(id: number) {
    opened = id;
    await tick();
    detailTitle?.focus();
  }

  async function closeDetail() {
    const id = opened;
    opened = undefined;
    await tick();
    document.getElementById(`inventory-card-${id}`)?.focus();
  }

  function blankDraft(item?: InventoryItem): InventoryDraft {
    return { projectId: item?.projectId, picId: item?.picId ?? '', name: item?.name ?? '', category: item?.category ?? '',
      quantity: item?.quantity?.toString() ?? '', serialNumber: item?.serialNumber ?? '', description: item?.description ?? '' };
  }

  async function loadProjects() {
    if (projectsLoading) return;
    projectsLoading = true; projectsError = ''; projects = [];
    try {
      const data = await api<{ projects: FinanceProject[] }>('/finance/projects', { cache: 'no-store', signal: lifetime.signal });
      if (!lifetime.signal.aborted) projects = data.projects;
    } catch {
      if (!lifetime.signal.aborted) projectsError = 'Proyek tidak dapat dimuat.';
    } finally { if (!lifetime.signal.aborted) projectsLoading = false; }
  }

  async function openMutation(next: NonNullable<typeof modal>) {
    modal = next; file = undefined; fileError = ''; error = ''; stale = false;
    if (next.mode === 'form') {
      draft = blankDraft(next.item);
      original = JSON.stringify(draft);
      if (!next.item) void loadProjects();
    }
    await tick();
    if (mutationDialog.isConnected && !mutationDialog.open) mutationDialog.showModal();
  }

  function dirty() { return modal?.mode === 'form' && (Boolean(file) || JSON.stringify(draft) !== original); }
  function closeMutation() { mutationDialog.close(); modal = undefined; file = undefined; }
  function cancelMutation() { if (!busy && (!dirty() || window.confirm(discardPrompt))) closeMutation(); }

  function choosePhoto(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    const picked = input.files?.[0];
    input.value = '';
    if (!picked) return;
    fileError = photoError(picked);
    if (!fileError) file = picked;
    error = '';
  }

  function mutationError(cause: unknown, editing: boolean) {
    stale = editing && cause instanceof APIError && [404, 409, 412].includes(cause.status);
    error = stale ? 'Barang sudah berubah atau dihapus. Muat ulang data sebelum melanjutkan.'
      : cause instanceof APIError && cause.status === 404 ? 'Proyek tidak ditemukan. Buka kembali form untuk memuat daftar proyek terbaru.'
      : cause instanceof APIError && cause.status === 413 ? 'Foto tidak boleh melebihi 1 MiB.'
      : cause instanceof APIError && cause.status === 400 ? 'Periksa isian dan pastikan foto JPEG, PNG, atau WebP dapat dibuka dan tidak melebihi 2048 × 2048 piksel.'
      : cause instanceof APIError ? cause.message : 'Perubahan tidak dapat disimpan.';
  }

  async function refreshAfterConflict() {
    if (dirty() && !window.confirm(discardPrompt)) return;
    closeMutation();
    opened = undefined;
    await loadItems();
  }

  async function save(event: SubmitEvent, item?: InventoryItem) {
    event.preventDefault();
    if (busy || stale || fileError) return;
    error = inventoryError(draft, file, Boolean(item));
    if (error) return;
    busy = true; notice = '';
    try {
      const result = await upload<{ item: InventoryItem }>(item ? itemPath(item) : inventoryPath,
        inventoryBody(draft, file, Boolean(item)), item ? 'PATCH' : 'POST', item && inventoryRevision(item));
      if (lifetime.signal.aborted) return;
      items = item ? items.map(row => row.id === item.id ? result.item : row) : [result.item, ...items];
      if (!detail) opened = undefined;
      closeMutation();
      notice = 'Barang berhasil disimpan.';
    } catch (cause) {
      if (!lifetime.signal.aborted) mutationError(cause, Boolean(item));
    } finally { if (!lifetime.signal.aborted) busy = false; }
  }

  async function remove(event: SubmitEvent, item: InventoryItem) {
    event.preventDefault();
    if (busy || stale) return;
    busy = true; error = ''; notice = '';
    try {
      await api<void>(itemPath(item), { method: 'DELETE', headers: inventoryRevision(item) });
      if (lifetime.signal.aborted) return;
      closeMutation();
      items = items.filter(row => row.id !== item.id);
      opened = undefined;
      notice = 'Barang berhasil dihapus.';
    } catch (cause) {
      if (!lifetime.signal.aborted) mutationError(cause, true);
    } finally { if (!lifetime.signal.aborted) busy = false; }
  }
</script>

<svelte:head><title>Inventaris Kantor · Finance MyHIS</title></svelte:head>
<main class="cash-table-inbox inventory" data-sveltekit-preload-data="off">
  <div class="inbox-top">
    <label class="inbox-search">
      <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="10.5" cy="10.5" r="5.5"/><path d="m15 15 5 5"/></svg>
      <input type="text" role="searchbox" aria-label="Search Inventaris Kantor" placeholder="Search Inventaris Kantor" bind:value={search} oninput={() => opened = undefined} />
      {#if search}<button type="button" class="inbox-icon" aria-label="Clear Search" onclick={() => { search = ''; opened = undefined; }}>×</button>{/if}
    </label>
  </div>
  {#if notice}<p role="status" class="inbox-note">{notice}</p>{/if}
  <div class="inbox-surface">
    <header class="inbox-toolbar">
      <div class="inbox-actions"><a href="/finance-app">Finance App</a><span aria-hidden="true">›</span><h1>Inventaris Kantor</h1></div>
      <div class="inbox-actions">
        <button type="button" class="inbox-primary" aria-haspopup="dialog" disabled={busy || loading || !!loadError} onclick={() => openMutation({ mode: 'form' })}><span aria-hidden="true">＋</span> Add</button>
        <button type="button" class="inbox-icon" class:active={filterCount > 0 || !!category} aria-label="Filter" aria-haspopup="dialog" title="Filter" onclick={openFilter}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 7h16M7 12h10m-7 5h4"/></svg>{#if filterCount || category}<small>{filterCount + Number(!!category)}</small>{/if}
        </button>
      </div>
    </header>
    <div class="inventory-gallery" class:has-detail={!!detail}>
      <nav class="inventory-rail" aria-label="Kategori inventaris">
        <button type="button" aria-pressed={category === ''} onclick={() => chooseCategory('')}><span>All</span><small>{matching.length}</small></button>
        {#each categoryRail as label (label)}
          <button type="button" aria-pressed={category === label} onclick={() => chooseCategory(label)}><span>{label}</span><small>{counts[label]}</small></button>
        {/each}
      </nav>
      <div class="inventory-cards" aria-busy={loading}>
        {#if loadError}
          <p role="alert">{loadError}</p><button type="button" onclick={loadItems}>Coba lagi</button>
        {:else if loading}<p role="status">Memuat inventaris…</p>
        {:else}
          {#each groups as group (group.id)}
            <section aria-labelledby={`inventory-project-${group.id}`}>
              <h2 id={`inventory-project-${group.id}`}>{group.name} <small>({group.items.length})</small></h2>
              <ul>
                {#each group.items as item (item.id)}
                  <li><button type="button" class="inventory-card" id={`inventory-card-${item.id}`} aria-expanded={opened === item.id} onclick={() => openDetail(item.id)}>
                    <span class="inventory-thumbnail">{#key item.revision}<img src={photoUrl(item)} alt="" width="52" height="52" loading="lazy" onerror={event => event.currentTarget.setAttribute('hidden', '')} />{/key}</span>
                    <strong>{item.name}</strong>
                  </button></li>
                {/each}
              </ul>
            </section>
          {:else}<p role="status" class="inbox-empty">No items</p>
          {/each}
        {/if}
      </div>
      {#if detail}
        {@const item = detail}
        <aside class="inbox-detail inventory-detail" aria-labelledby="inventory-detail-title">
          <header class="inbox-toolbar">
            <h2 id="inventory-detail-title" tabindex="-1" bind:this={detailTitle}>{item.name}</h2>
            <div class="inbox-actions">
              <button type="button" class="inbox-icon" title="Prev" aria-label="Prev" disabled={index <= 0} onclick={() => openDetail(galleryOrder[index - 1].id)}>‹</button>
              <button type="button" class="inbox-icon" title="Next" aria-label="Next" disabled={index >= galleryOrder.length - 1} onclick={() => openDetail(galleryOrder[index + 1].id)}>›</button>
              <button type="button" class="inbox-icon" title="Close" aria-label="Close" onclick={closeDetail}>×</button>
            </div>
          </header>
          <div class="inbox-detail-body">
            <div class="inbox-actions inventory-detail-actions">
              <button type="button" class="inbox-primary" aria-haspopup="dialog" disabled={busy} onclick={() => openMutation({ mode: 'form', item })}>Edit</button>
              <button type="button" aria-haspopup="dialog" disabled={busy} onclick={() => openMutation({ mode: 'delete', item })}>Delete</button>
            </div>
            <dl>
              <div><dt>PIC ID</dt><dd>{item.picId}</dd></div>
              <div><dt>Nama PIC</dt><dd>Tidak tersedia</dd></div>
              <div><dt>Nama Project</dt><dd>{item.projectName}</dd></div>
              <div><dt>Nama Barang</dt><dd>{item.name}</dd></div>
              <div><dt>Kategori</dt><dd>{item.category}</dd></div>
              {#if item.quantity != null}<div><dt>Jumlah</dt><dd>{item.quantity}</dd></div>{/if}
              {#if item.serialNumber}<div><dt>Serial Number</dt><dd>{item.serialNumber}</dd></div>{/if}
              <div><dt>Foto</dt><dd><img class="inventory-photo" src={photoUrl(item)} alt={`Foto ${item.name}`} /></dd></div>
              <div><dt>Keterangan</dt><dd>{item.description ?? ''}</dd></div>
            </dl>
          </div>
        </aside>
      {/if}
    </div>
  </div>

  <dialog bind:this={filterDialog} aria-labelledby="inventory-filter-title">
    <form onsubmit={applyFilters}>
      <header class="inbox-toolbar"><h2 id="inventory-filter-title">Filter</h2><button type="button" class="inbox-icon" aria-label="Tutup filter" onclick={() => filterDialog.close()}>×</button></header>
      <div class="inbox-fields">
        <label>PIC ID<input bind:value={filterDraft.picId} /></label>
        <label>Nama PIC<input value="Tidak tersedia" disabled /></label>
        <label><span id="inventory-filter-project">Nama Project</span><select aria-labelledby="inventory-filter-project" bind:value={filterDraft.projectId}><option value="">Semua</option>{#each projectsInGallery as project (project.id)}<option value={String(project.id)}>{project.name}</option>{/each}</select></label>
        <label>Nama Barang<input bind:value={filterDraft.name} /></label>
        <label><span id="inventory-filter-category">Kategori</span><select aria-labelledby="inventory-filter-category" bind:value={filterDraft.category}><option value="">Semua</option>{#each categoryRail as label (label)}<option value={label}>{label}</option>{/each}</select></label>
        <label>Jumlah<input inputmode="numeric" pattern="[0-9]+" bind:value={filterDraft.quantity} /></label>
        <label><span id="inventory-filter-photo">Foto</span><select aria-labelledby="inventory-filter-photo" bind:value={filterDraft.photo}><option value="">Semua</option><option value="with">Ada foto</option><option value="without">Tanpa foto</option></select></label>
        <label>Keterangan<input bind:value={filterDraft.description} /></label>
      </div>
      <footer class="inbox-toolbar"><button type="button" onclick={() => filterDraft = {}}>Clear</button><button type="submit" class="inbox-primary">Done</button></footer>
    </form>
  </dialog>

  <dialog bind:this={mutationDialog} class="inventory-mutation" aria-labelledby="inventory-mutation-title" oncancel={event => { event.preventDefault(); cancelMutation(); }}>
    {#if modal?.mode === 'form'}
      {@const item = modal.item}
      <form onsubmit={event => save(event, item)}>
        <header class="inbox-toolbar"><h2 id="inventory-mutation-title">Inventaris Kantor Form</h2>
          <div class="inbox-actions"><button type="button" disabled={busy} onclick={cancelMutation}>Cancel</button><button type="submit" class="inbox-primary" disabled={busy || stale || !!fileError || (!item && !projects.length)}>Save</button></div>
        </header>
        {#if error}<p role="alert" class="inbox-note">{error}</p>{/if}
        {#if stale}<p class="inbox-note"><button type="button" onclick={refreshAfterConflict}>Muat ulang data</button></p>{/if}
        {#if !item}
          {#if projectsLoading}<p class="inbox-note" role="status">Memuat proyek…</p>
          {:else if projectsError}<p class="inbox-note"><span role="alert">{projectsError}</span> <button type="button" onclick={loadProjects}>Coba lagi</button></p>
          {:else if !projects.length}<p class="inbox-note" role="status">Belum ada proyek. Tambahkan proyek terlebih dahulu.</p>{/if}
        {/if}
        <fieldset class="inbox-fields inventory-form" disabled={busy || stale} aria-label="Data inventaris">
          <label>PIC ID *<input required bind:value={draft.picId} /></label>
          {#if item}
            <label>Nama PIC<input value="Tidak tersedia" readonly /></label>
            <label>Nama Project<input value={item.projectName} readonly /></label>
          {/if}
          <label>Nama Barang *<input required bind:value={draft.name} /></label>
          <label><span id="inventory-form-category">Kategori *</span><select required aria-labelledby="inventory-form-category" bind:value={draft.category}><option value="" disabled>Pilih kategori</option>{#each inventoryCategories as label (label)}<option value={label}>{label}</option>{/each}</select></label>
          <label>Jumlah *<input required inputmode="numeric" pattern="[0-9]+" bind:value={draft.quantity} /></label>
          <label>Serial Number<input inputmode="numeric" pattern="[0-9]+" bind:value={draft.serialNumber} /></label>
          <label>Foto{item ? '' : ' *'}<input type="file" aria-required={!item} accept={inventoryPhotoAccept} onchange={choosePhoto} /></label>
          <div class="inventory-photo-controls">
            <input type="file" hidden capture="environment" accept={inventoryPhotoAccept} bind:this={cameraInput} onchange={choosePhoto} />
            <p>JPEG, PNG, atau WebP · maks. 1 MiB dan 2048 × 2048 piksel{item ? ' · foto lama dipertahankan jika tidak diganti' : ''}</p>
            <button type="button" onclick={() => cameraInput?.click()}>Kamera</button>
            {#if file || fileError}<button type="button" onclick={() => { file = undefined; fileError = ''; error = ''; }}>Batalkan pilihan foto</button>{/if}
            {#if fileError}<p role="alert">{fileError}</p>{/if}
            {#if file}<p>{file.name}</p>{/if}
            {#if preview || item}<img class="inventory-photo" src={preview || (item && photoUrl(item))} alt={preview ? 'Pratinjau foto' : 'Foto saat ini'} />{/if}
          </div>
          <label>Keterangan<textarea rows="3" bind:value={draft.description}></textarea></label>
          {#if !item}
            <label><span id="inventory-form-project">Nama Project *</span><select required aria-labelledby="inventory-form-project" bind:value={draft.projectId} disabled={projectsLoading || !projects.length}>
              <option value={undefined} disabled>Pilih proyek</option>{#each projects as project (project.id)}<option value={project.id}>{project.name}</option>{/each}
            </select></label>
          {/if}
        </fieldset>
      </form>
    {:else if modal?.mode === 'delete'}
      {@const item = modal.item}
      <form onsubmit={event => remove(event, item)}>
        <header class="inbox-toolbar"><h2 id="inventory-mutation-title">Hapus barang?</h2></header>
        <div class="inbox-fields"><p>Hapus <strong>{item.name}</strong> dari inventaris?</p>{#if error}<p role="alert">{error}</p>{/if}</div>
        <footer class="inbox-toolbar"><button type="button" disabled={busy} onclick={cancelMutation}>Cancel</button>
          {#if stale}<button type="button" onclick={refreshAfterConflict}>Muat ulang data</button>
          {:else}<button type="submit" disabled={busy} class="inventory-danger">Delete</button>{/if}
        </footer>
      </form>
    {/if}
  </dialog>
</main>

<style>
  .inventory-gallery { display:grid; grid-template-columns:clamp(10rem,24%,19rem) minmax(0,1fr); }
  .inventory-gallery.has-detail { grid-template-columns:clamp(9rem,19%,15rem) minmax(0,1fr) minmax(16rem,34%); }
  .inventory-rail { display:flex; flex-direction:column; gap:.3rem; padding:.7rem; border-inline-end:1px solid var(--inbox-line); }
  .inventory-rail button { display:flex; align-items:center; justify-content:space-between; gap:.6rem; text-align:start; min-height:2.3rem; padding:.4rem .75rem; border:0; border-radius:3px; color:inherit; background:transparent; font-size:.84rem; }
  .inventory-rail button:hover,.inventory-rail button[aria-pressed=true] { background:#e4f1fb; color:#15598f; }
  .inventory-cards { min-height:22rem; padding:.75rem; background:#f2f3f5; }
  .inventory-cards h2 { margin:.6rem .8rem .9rem; font-size:.88rem; }
  .inventory-cards small { font-weight:400; }
  .inventory-cards ul { display:grid; gap:1.15rem; margin:0 0 1.3rem; padding:0; list-style:none; }
  .inventory-card { display:flex; align-items:center; gap:1.05rem; width:100%; min-height:5.65rem; padding:1rem 1.15rem; border:1px solid var(--inbox-line); background:#fff; color:inherit; text-align:start; overflow-wrap:anywhere; }
  .inventory-card:hover,.inventory-card[aria-expanded=true] { background:#eaf3fc; border-color:#b6d1e5; }
  .inventory-thumbnail { flex:none; display:block; overflow:hidden; width:52px; height:52px; border-radius:50%; background:#e1e6eb; }
  .inventory-thumbnail img { object-fit:cover; }
  .inventory-detail-actions { margin-bottom:.9rem; }
  .inventory-photo { display:block; max-width:100%; max-height:15rem; object-fit:contain; }
  .inventory dialog.inventory-mutation { width:min(94vw,36rem); }
  .inventory-form { min-width:0; margin:0; border:none; }
  .inventory-form textarea { min-width:0; padding:.35rem .45rem; border:1px solid #a9afb7; border-radius:4px; }
  .inventory-form input[readonly] { background:#f5f6f7; }
  .inventory-photo-controls { margin-inline-start:calc((100% - .5rem) / 2.4 + .5rem); min-width:0; overflow-wrap:anywhere; }
  .inventory-photo-controls p { margin:.25rem 0; font-size:.83rem; }
  .inventory-photo-controls .inventory-photo { margin-top:.45rem; max-height:9rem; }
  .inventory-danger { background:var(--his-danger); color:white; border-color:var(--his-danger); }
  @media(max-width:900px) {
    .inventory-gallery.has-detail { grid-template-columns:clamp(10rem,24%,19rem) minmax(0,1fr); }
    .inventory-detail { grid-column:2; grid-row:1; border-left:0; border-bottom:1px solid var(--inbox-line); }
    .inventory-gallery.has-detail .inventory-rail { grid-row:1 / span 2; }
    .inventory-gallery.has-detail .inventory-cards { grid-column:2; }
  }
  @media(max-width:650px) {
    .inventory-gallery,.inventory-gallery.has-detail { grid-template-columns:minmax(0,1fr); }
    .inventory-gallery.has-detail .inventory-rail { grid-row:1; }
    .inventory-detail { grid-column:1; grid-row:2; }
    .inventory-gallery.has-detail .inventory-cards { grid-column:1; }
    .inventory-rail { flex-direction:row; overflow:auto; border-inline-end:0; border-bottom:1px solid var(--inbox-line); }
    .inventory-rail button { flex:none; }
    .inventory-card { min-height:4.7rem; padding:.75rem; }
    .inventory :global(.inbox-fields input),.inventory :global(.inbox-fields select),.inventory-form textarea { font-size:16px; }
    .inventory-form label { grid-template-columns:minmax(0,1fr); gap:.2rem; }
    .inventory-photo-controls { margin-inline-start:0; }
  }
</style>
