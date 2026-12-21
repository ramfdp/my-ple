<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { api, assetUrl, APIError } from '$lib/api';

  import { filterProjects, projectLabel, projectPayload, validProjectCode, imageError, readImage, type FinanceProject, type ImageFilter } from '$lib/finance-projects';
  import './projects.css';

  let { title, projectBase, manageProjects = false }: { title: string; projectBase: string; manageProjects?: boolean } = $props();

  let projects = $state<FinanceProject[]>([]), loading = $state(true), failed = $state(false);
  let search = $state(''), filter = $state<ImageFilter>('all');
  let matches = $derived(filterProjects(projects, search, filter));
  const projectsPath = '/finance/projects';
  let openMenu = $state<number>(), selected = $state<FinanceProject>(), deleting = $state(false);
  type Preview = { counts: { entries: number; inventory: number; journal: number; cash: number; guests: number }; confirmation: string };
  let preview = $state<Preview>(), confirmed = $state(false);
  let request = 0;
  let addButton: HTMLButtonElement;
  let dialog: HTMLDialogElement, name = $state(''), code = $state(''), files = $state<FileList>(), saving = $state(false), message = $state('');
  let dialogTitle = $derived(deleting ? 'Hapus proyek' : selected ? 'Edit proyek' : 'Tambah proyek');
  async function load() {
    loading = true; failed = false;
    try { projects = (await api<{projects: FinanceProject[]}>(projectsPath)).projects; }
    catch { failed = true; } finally { loading = false; }
  }
  onMount(() => { void load(); });
  function focusActions(id?: number) {
    (document.getElementById(`project-actions-${id}`) ?? addButton).focus();
  }
  function dismissMenu(event: MouseEvent) {
    if (event.target instanceof Element && !event.target.closest('.project-menu')) openMenu = undefined;
  }
  function menuKey(event: KeyboardEvent) {
    if (event.key !== 'Escape' || openMenu === undefined) return;
    const id = openMenu;
    openMenu = undefined;
    focusActions(id);
  }
  async function open(project?: FinanceProject, remove = false) {
    openMenu = undefined;
    selected = project;
    deleting = remove;
    name = project?.name ?? '';
    code = project?.code ?? '';
    files = new DataTransfer().files;
    message = '';
    await tick();
    dialog.showModal();
    const current = ++request;
    preview = undefined;
    confirmed = false;
    if (remove && project) {
      try {
        const result = await api<Preview>(`${projectsPath}/${project.id}?preview=delete`);
        if (!result.confirmation || !result.counts) throw new Error();
        if (current === request) preview = result;
      } catch {
        if (current === request) message = 'Data proyek gagal diperiksa. Tutup dialog dan coba lagi.';
      }
    }
  }
  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (saving) return;
    const id = selected?.id;
    const path = id === undefined ? projectsPath : `${projectsPath}/${id}`;
    const file = files?.[0];
    if (!deleting) {
      message = !name.trim() ? 'Masukkan nama proyek.' : !validProjectCode(code) ? 'Gunakan hanya angka untuk kode proyek.' : imageError(file);
      if (message) return;
    }
    saving = true;
    try {
      if (deleting) {
        if (!preview || !confirmed) return;
        await api<void>(`${path}?confirmDelete=${encodeURIComponent(preview.confirmation)}`, {method:'DELETE'});
        projects = projects.filter(project => project.id !== id);
      } else {
        const image = file ? await readImage(file) : undefined;
        const {project} = await api<{project:FinanceProject}>(path, {
          method: id === undefined ? 'POST' : 'PATCH',
          body: JSON.stringify(projectPayload(name, code, image))
        });
        if (id === undefined) {
          projects = [...projects, project];
          search = '';
          filter = 'all';
        } else {
          projects = projects.map(row => row.id === id ? project : row);
        }
      }
      await tick();
      dialog.close();
    } catch (error) {
      if (deleting && error instanceof APIError && error.status === 409) {
        preview = undefined;
        message = error.message;
      } else message = deleting ? 'Proyek belum terhapus. Coba lagi.' : 'Proyek belum tersimpan. Periksa kode, nama, atau gambar dan coba lagi.';
    }
    finally { saving = false; }
  }
</script>
<svelte:head><title>{title} | Finance App</title></svelte:head>
<svelte:window onclick={dismissMenu} onkeydown={menuKey} />
<main class="dashboard-page project-page" data-sveltekit-preload-data="off">
  <header><h1>{title}</h1></header>
  <div class="project-tools">
    <label>Nama proyek<input type="search" placeholder="Cari proyek…" bind:value={search} /></label>
    <label>Gambar proyek<select bind:value={filter}><option value="all">Semua proyek</option><option value="with">Dengan gambar</option><option value="without">Tanpa gambar</option></select></label>
  </div>
  {#if loading}<p role="status">Memuat proyek…</p>
  {:else if failed}<p role="alert">Daftar proyek tidak dapat dimuat.</p><button onclick={load}>Coba lagi</button>
  {:else if !projects.length}<p class="project-note">untuk saat ini belum proyek yang berjalan, ketuk icon + untuk menambahkan proyek</p>
  {:else if !matches.length}<p role="status">Tidak ada proyek yang cocok dengan filter.</p>
  {:else}<ul class="project-grid" aria-label="Daftar proyek">
    {#each matches as project (project.id)}
      <li>
        <a class="project-card" href={`${projectBase}/${project.id}`}>
          <div class="project-cover">{#if project.image}<img src={assetUrl(project.image)} alt="" />{:else}<span aria-hidden="true">{project.name.slice(0,1)}</span>{/if}</div>
          <strong>{projectLabel(project)}</strong>
        </a>
        {#if manageProjects}
          <div class="project-menu" class:expanded={openMenu === project.id}>
            <button class="project-menu-trigger" type="button" id={`project-actions-${project.id}`}
              aria-label={`Aksi proyek ${project.name}`} aria-expanded={openMenu === project.id}
              onclick={() => openMenu = openMenu === project.id ? undefined : project.id}>⋮</button>
            {#if openMenu === project.id}
              <div class="project-menu-actions">
                <button type="button" onclick={() => open(project)}>Edit proyek</button>
                <button type="button" onclick={() => open(project, true)}>Hapus proyek</button>
              </div>
            {/if}
          </div>
        {/if}
      </li>
    {/each}
  </ul>{/if}
  <button class="project-add" aria-label="Tambah proyek" bind:this={addButton} disabled={loading || failed} onclick={() => open()}>+</button>
  <dialog bind:this={dialog} aria-labelledby="project-dialog-title" onclose={() => focusActions(selected?.id)} oncancel={(e) => { if (saving) e.preventDefault(); }}>
    <form onsubmit={save}>
      <h2 id="project-dialog-title">{dialogTitle}</h2>
      {#if deleting}
        <p>Proyek <strong>{selected?.name}</strong> dan seluruh data berikut akan dihapus permanen, termasuk lampiran. Tindakan ini tidak dapat dibatalkan.</p>
        {#if preview}
          {@const counts = preview.counts}
          <ul aria-live="polite">
            <li>{counts.entries} transaksi atau rekap pengajuan</li>
            <li>{counts.cash} pengajuan kas</li>
            <li>{counts.inventory} catatan inventaris</li>
            <li>{counts.journal} entri jurnal</li>
            <li>{counts.guests} akses tamu</li>
          </ul>
          <label class="delete-confirm"><input type="checkbox" required bind:checked={confirmed} disabled={saving} />Saya sudah memeriksa data dan menyetujui penghapusan permanen.</label>
        {:else if !message}
          <p role="status">Memeriksa data proyek...</p>
        {/if}
      {:else}
        <label>Kode Proyek (opsional)<input type="text" inputmode="numeric" pattern="[0-9]*" placeholder="504" title="Gunakan hanya angka (0–9)" bind:value={code} disabled={saving} /></label>
        <label>Nama proyek<input required bind:value={name} disabled={saving} /></label>
        {#if selected?.image}<img class="project-current-image" src={assetUrl(selected.image)} alt="Gambar proyek saat ini" />{/if}
        <label>{selected ? 'Ganti gambar proyek (opsional)' : 'Gambar proyek (opsional)'}<input type="file" accept="image/png,image/jpeg,image/webp" bind:files disabled={saving} /></label>
        <small>PNG, JPEG, atau WebP · Maksimal 256 KiB</small>
      {/if}
      {#if message}<p role="alert">{message}</p>{/if}
      <div class="project-actions">
        <button type="button" disabled={saving} onclick={() => dialog.close()}>Batal</button>
        <button disabled={saving || (deleting && (!preview || !confirmed))}>{deleting ? (saving ? 'Menghapus…' : 'Hapus permanen') : (saving ? 'Menyimpan…' : 'Simpan')}</button>
      </div>
    </form>
  </dialog>
</main>
