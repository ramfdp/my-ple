<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '$lib/api';
  import { filterProjects, imageError, readImage, type FinanceProject, type ImageFilter } from '$lib/finance-projects';
  import './projects.css';

  let projects = $state<FinanceProject[]>([]), loading = $state(true), failed = $state(false);
  let search = $state(''), filter = $state<ImageFilter>('all');
  let matches = $derived(filterProjects(projects, search, filter));
  let dialog: HTMLDialogElement, name = $state(''), files = $state<FileList>(), saving = $state(false), message = $state('');
  async function load() {
    loading = true; failed = false;
    try { projects = (await api<{projects: FinanceProject[]}>('/finance/projects')).projects; }
    catch { failed = true; } finally { loading = false; }
  }
  onMount(() => { void load(); });
  function open() {
    name = ''; files = new DataTransfer().files; message = ''; dialog.showModal();
  }
  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (saving) return;
    const file = files?.[0];
    message = !name.trim() ? 'Masukkan nama proyek.' : imageError(file);
    if (message) return;
    saving = true;
    try {
      const image = file ? await readImage(file) : '';
      const {project} = await api<{project:FinanceProject}>('/finance/projects', {method:'POST', body:JSON.stringify({name:name.trim(), image})});
      projects = [...projects, project]; search = ''; filter = 'all'; dialog.close();
    } catch { message = 'Proyek belum tersimpan. Periksa gambar dan coba lagi.'; }
    finally { saving = false; }
  }
</script>
<svelte:head><title>Dashboard Project | Finance App</title></svelte:head>
<main class="dashboard-page project-page" data-sveltekit-preload-data="off">
  <a href="/finance-app">← Finance App</a>
  <header><h1>Dashboard Project</h1></header>
  <div class="project-tools">
    <label>Nama proyek<input type="search" placeholder="Cari proyek…" bind:value={search} /></label>
    <label>Gambar proyek<select bind:value={filter}><option value="all">Semua proyek</option><option value="with">Dengan gambar</option><option value="without">Tanpa gambar</option></select></label>
  </div>
  {#if loading}<p role="status">Memuat proyek…</p>
  {:else if failed}<p role="alert">Daftar proyek tidak dapat dimuat.</p><button onclick={load}>Coba lagi</button>
  {:else if !projects.length}<p class="project-note">untuk saat ini belum proyek yang berjalan, ketuk icon + untuk menambahkan proyek</p>
  {:else if !matches.length}<p role="status">Tidak ada proyek yang cocok dengan filter.</p>
  {:else}<ul class="project-grid" aria-label="Daftar proyek">
    {#each matches as project (project.id)}<li><a class="project-card" href={`/finance-app/dashboard-project/${project.id}`}>
      <div class="project-cover">{#if project.image}<img src={project.image} alt="" />{:else}<span aria-hidden="true">{project.name.slice(0,1)}</span>{/if}</div>
      <strong>{project.name}</strong></a></li>{/each}
  </ul>{/if}
  <button class="project-add" aria-label="Tambah proyek" disabled={loading || failed} onclick={open}>+</button>
  <dialog bind:this={dialog} aria-labelledby="project-dialog-title" oncancel={(e) => { if (saving) e.preventDefault(); }}>
    <form onsubmit={save}><h2 id="project-dialog-title">Tambah proyek</h2>
      <label>Nama proyek<input required bind:value={name} disabled={saving} /></label>
      <label>Gambar proyek (opsional)<input type="file" accept="image/png,image/jpeg,image/webp" bind:files disabled={saving} /></label>
      <small>PNG, JPEG, atau WebP · Maksimal 256 KiB</small>
      {#if message}<p role="alert">{message}</p>{/if}
      <div class="project-actions"><button type="button" disabled={saving} onclick={() => dialog.close()}>Batal</button><button disabled={saving}>{saving ? 'Menyimpan…' : 'Simpan'}</button></div>
    </form>
  </dialog>
</main>
