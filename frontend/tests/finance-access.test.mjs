import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { after, before, test } from 'node:test';
import { createServer as vite } from 'vite';

let api, app, base;
before(async () => {
  const roles = { finance: 'Finance', lokal: 'Keuangan', admin: 'Admin', hr: 'HR', management: 'Management' };
  api = createServer((req, res) => {
    if (req.url === '/guest/projects/12') {
      if (req.headers.cookie !== 'myhis_guest_12=guest-fixture') return res.writeHead(401).end();
      return res.writeHead(200, { 'Content-Type': 'application/json' }).end(JSON.stringify({ guest_name: '44312_504/merapi_1', project: { id: 12, name: 'JAKG', image: '' } }));
    }
    assert.equal(req.url, '/auth/me');
    const token = /^my_ple_session=([a-z]+)$/.exec(req.headers.cookie ?? '')?.[1];
    if (token === 'down') return res.writeHead(503).end();
    const role = roles[token];
    if (!role) return res.writeHead(401).end();
    res.writeHead(200, { 'Content-Type': 'application/json' }).end(JSON.stringify({ user: { role } }));
  });
  await new Promise(resolve => api.listen(0, '127.0.0.1', resolve));
  process.env.FINANCE_AUTH_ORIGIN = `http://127.0.0.1:${api.address().port}`;
  app = await vite({ server: { host: '127.0.0.1', port: 0, hmr: false } });
  await app.listen();
  base = `http://127.0.0.1:${app.httpServer.address().port}`;
});
after(async () => {
  await app?.close();
  if (api) await new Promise(resolve => api.close(resolve));
  delete process.env.FINANCE_AUTH_ORIGIN;
});
const get = (path, token) => fetch(`${base}${path}`, {
  redirect: 'manual', headers: token ? { cookie: `my_ple_session=${token}`, 'x-role': 'Finance' } : {}
});
for (const token of ['finance', 'lokal']) test(`${token} dapat membuka route`, async () => {
  const response = await get('/finance-app', token);
  assert.equal(response.status, 200);
  // Root layout hides child markup on SSR until the browser hydrates its session.
  assert.match(await response.text(), /Memeriksa sesi/);
});
for (const token of ['hr', 'management', 'admin']) test(`${token} ditolak meski header mengaku Finance`, async () => {
  const response = await get('/finance-app', token);
  assert.equal(response.status, 403);
  assert.match(response.headers.get('cache-control') ?? '', /no-store/);
});
for (const token of [undefined, 'expired']) test(`sesi ${token ?? 'kosong'} diarahkan ke login`, async () => {
  const response = await get('/finance-app', token);
  assert.equal(response.status, 303);
  assert.equal(response.headers.get('location'), '/');
});
test('public guest form renders on SSR without the session gate', async () => {
  const response = await get('/form/pengajuan-kas');
  assert.equal(response.status, 200);
  const html = await response.text();
  assert.match(html, /name="picId"/);
  assert.doesNotMatch(html, /Memeriksa sesi|class="feature-shell"/);
  assert.equal((await get('/finance-app/pengajuan-kas')).status, 303);
});
test('tamu dapat membuka halaman masuk proyek tanpa sesi pegawai', async () => {
  const response = await get('/tamu/proyek/12/masuk');
  assert.equal(response.status, 200);
  const html = await response.text();
  assert.match(html, /Kirim tautan masuk/);
  assert.doesNotMatch(html, /Memeriksa sesi/);
  assert.equal((await get('/finance-app/dashboard-project/12')).status, 303);
});
test('gangguan autentikasi gagal tertutup', async () => {
  assert.equal((await get('/finance-app', 'down')).status, 503);
});

test('cookie tamu hanya membuka tampilan proyek tanpa navigasi internal', async () => {
  const options = { headers: { cookie: 'myhis_guest_12=guest-fixture' }, redirect: 'manual' };
  const dashboard = await fetch(base + '/tamu/proyek/12', options);
  assert.equal(dashboard.status, 200);
  const html = await dashboard.text();
  assert.match(html, /Tamu: 44312_504\/merapi_1</);
  assert.match(html, /Keluar dari proyek/);
  assert.match(html, /Finance App · JAKG/);
  const project = await fetch(base + '/tamu/proyek/12/dashboard-project', options);
  assert.match(await project.text(), /← Finance App/);
  const form = await fetch(base + '/tamu/proyek/12/pengajuan-kas/baru', options);
  assert.match(await form.text(), /← Pengajuan KAS · JAKG/);
  for (const slug of ['dashboard-project', 'pengajuan-kas', 'pengeluaran-kas', 'inventaris-kantor', 'jurnal']) {
    const path = '/tamu/proyek/12/' + slug;
    assert.ok(html.includes('href="'+path+'"'));
    assert.equal((await fetch(base + path, options)).status, 200);
    assert.equal((await fetch(base + path.replace('/12/', '/13/'), options)).status, 303);
  }
  assert.doesNotMatch(html, /href="\/finance-app|class="feature-shell"|Akses tamu<\/summary>/);
  for (const path of ['/finance-app', '/finance-app/dashboard-project/12', '/finance-app/jurnal']) {
    const response = await fetch(base + path, options);
    assert.equal(response.status, 303);
    assert.equal(response.headers.get('location'), '/');
  }
});

for (const slug of ['dashboard-project', 'dashboard-project/1', 'pengajuan-kas', 'pengajuan-kas/1', 'pengajuan-kas/tanpa-proyek', 'pengeluaran-kas', 'pengeluaran-kas/1', 'inventaris-kantor', 'inventaris-kantor/1', 'jurnal', 'jurnal/1']) {
  test(`${slug}: akses Finance dan batas akses Admin`, async () => {
    assert.equal((await get(`/finance-app/${slug}`, 'finance')).status, 200);
    assert.equal((await get(`/finance-app/${slug}`, 'admin')).status, slug.startsWith('pengajuan-kas') ? 200 : 403);
  });
  test(`${slug}: HR ditolak lewat URL langsung`, async () => {
    assert.equal((await get(`/finance-app/${slug}`, 'hr')).status, 403);
  });
}
test('slug di luar katalog adalah 404 untuk Finance', async () => {
  assert.equal((await get('/finance-app/bukan-menu', 'finance')).status, 404);
});
test('cash project picker receives scoped navigation for admins', async () => {
 const response = await get('/finance-app/pengajuan-kas/__data.json', 'admin');
 const data = await response.json();
 const layout = data.nodes.find(node => node?.data?.[0]?.adminReview !== undefined).data;
 assert.equal(layout[layout[0].adminReview], true);
});
