// Opt-in: PLAYWRIGHT_MODULE=playwright-core CHROMIUM_PATH=<chrome> node tests/finance-inventory-browser.mjs
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { createServer as vite } from 'vite';

const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const route = '/finance-app/inventaris-kantor';
const apiPath = '/finance/inventory';
const projects = [{ id: 2, name: 'Proyek Alfa', image: '' }, { id: 3, name: 'Proyek Beta', image: '' }];
const pixels = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+Z2uoAAAAASUVORK5CYII=', 'base64');
const limitPhoto = Buffer.concat([pixels, Buffer.alloc(1048576 - pixels.length)]);
const replacement = Buffer.concat([pixels, Buffer.from([4, 5, 6])]);
const entry = { id: 1, revision: 4, projectId: 2, projectName: 'Proyek Alfa', picId: 'PIC-7', name: 'Laptop', category: 'Elektronik', quantity: 2, serialNumber: '0007', description: 'Utara' };
const items = new Map([[1, entry], [2, { ...entry, id: 2, name: 'Multimeter', category: 'Alat Ukur', quantity: 1, serialNumber: '', description: '' }]]);
const photos = new Map([[1, pixels], [2, pixels]]);
const mutations = [], unexpected = [];
let role = 'Finance', origin, reject = false, failProjectList = true;
const api = createServer(async (req, res) => {
  const { pathname, searchParams } = new URL(req.url, 'http://127.0.0.1');
  const send = (status, data, headers = {}) => res.writeHead(status, { 'Content-Type': 'application/json', ...headers }).end(data === undefined ? undefined : JSON.stringify(data));
  if (req.headers.origin) {
    res.setHeader('Access-Control-Allow-Origin', origin);
    res.setHeader('Access-Control-Allow-Credentials', 'true');
  }
  if (req.method === 'OPTIONS') return send(204, undefined, { 'Access-Control-Allow-Methods': 'GET, POST, PATCH, DELETE', 'Access-Control-Allow-Headers': 'Content-Type, If-Match' });
  if (!req.headers.cookie?.split('; ').includes('my_ple_session=inventory-fixture')) return send(401, {});
  if (pathname === '/auth/me') return send(200, { user: { id: 'fixture', username: 'fixture', name: 'Fixture', role, language: 'en' } });
  if (pathname === '/notifications/stream') return send(204);
  if (pathname.startsWith('/notifications')) return send(200, { notifications: [], unreadCount: 0 });
  if (role !== 'Finance') return send(403, {});
  if (pathname === '/finance/projects') {
    if (req.method === 'GET') {
      if (failProjectList) {
        failProjectList = false;
        return send(503, {});
      }
      return send(200, { projects });
    }
    const data = JSON.parse(await new Response(req).text());
    const project = { id: 4, ...data };
    projects.push(project);
    return send(201, { project });
  }
  if (pathname.startsWith('/finance/projects/')) {
    const project = projects.find(row => String(row.id) === pathname.split('/').at(-1));
    return project ? send(200, { project }) : send(404, {});
  }
  if (pathname === apiPath && req.method === 'GET') {
    const projectId = Number(searchParams.get('projectId'));
    assert.ok(projectId);
    return send(200, { items: [...items.values()].filter(item => item.projectId === projectId) });
  }
  const id = Number(pathname.split('/')[3]);
  if (pathname.endsWith('/photo')) {
    const photo = photos.get(id);
    if (!photo) return send(404, {});
    return res.writeHead(200, { 'Content-Type': 'image/png', 'Cache-Control': 'no-store' }).end(photo);
  }
  try {
    if (req.method === 'DELETE') {
      mutations.push({ method: req.method, revision: req.headers['if-match'] });
      assert.equal(req.headers['if-match'], `"${items.get(id).revision}"`);
      items.delete(id); photos.delete(id);
      return send(204);
    }
    if (req.method === 'POST' || req.method === 'PATCH') {
      assert.match(req.headers['content-type'], /^multipart\/form-data; boundary=/);
      const data = await new Response(req, { headers: { 'Content-Type': req.headers['content-type'] } }).formData();
      const { photo, ...fields } = Object.fromEntries(data);
      const bytes = photo && Buffer.from(await photo.arrayBuffer());
      mutations.push({ method: req.method, revision: req.headers['if-match'], fields, bytes });
      if (reject) { reject = false; return send(412, {}); }
      const create = req.method === 'POST';
      const result = { ...(create ? {} : items.get(id)), ...fields, quantity: Number(fields.quantity) };
      if (create) {
        assert.equal(req.headers['if-match'], undefined);
        result.id = 5; result.revision = 1; result.projectId = Number(fields.projectId);
        result.projectName = projects.find(project => project.id === result.projectId).name;
        assert.equal(photo.type, 'image/png');
      } else {
        assert.equal(req.headers['if-match'], `"${result.revision}"`);
        assert.ok(!('projectId' in fields));
        result.revision++;
      }
      items.set(result.id, result);
      if (bytes) photos.set(result.id, bytes);
      return send(create ? 201 : 200, { item: result });
    }
    return send(204);
  } catch (error) {
    unexpected.push(error);
    return send(500, {});
  }
});

await new Promise(resolve => api.listen(0, '127.0.0.1', resolve));
const apiOrigin = `http://127.0.0.1:${api.address().port}`;
process.env.FINANCE_AUTH_ORIGIN = apiOrigin;
process.env.VITE_API_URL = apiOrigin;
let app, browser;
try {
  app = await vite({ server: { host: '127.0.0.1', port: 0, hmr: false } });
  await app.listen();
  origin = `http://127.0.0.1:${app.httpServer.address().port}`;
  browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH, headless: true });
  const context = await browser.newContext({ viewport: { width: 1360, height: 900 }, reducedMotion: 'reduce' });
  await context.addCookies([{ name: 'my_ple_session', value: 'inventory-fixture', url: origin }]);
  const page = await context.newPage();
  page.setDefaultTimeout(8000);
  page.on('pageerror', error => unexpected.push(error));
  assert.equal((await page.goto(`${origin}/finance-app`)).status(), 200);
  await page.getByRole('link', { name: 'Inventaris Kantor', exact: true }).click();
  await page.getByRole('alert').filter({ hasText: 'Daftar proyek tidak dapat dimuat.' }).waitFor();
  await page.getByRole('button', { name: 'Coba lagi' }).click();
  await page.getByRole('link', { name: 'Proyek Alfa' }).waitFor();
  await page.getByRole('button', { name: 'Tambah proyek' }).click();
  await page.getByRole('dialog').getByLabel('Nama proyek', { exact: true }).fill('Proyek Baru');
  await page.getByRole('button', { name: 'Simpan' }).click();
  await page.getByRole('link', { name: 'Proyek Baru' }).click();
  await page.getByRole('heading', { name: 'Proyek Baru', exact: true }).waitFor();
  await page.getByText('No items').waitFor();
  const backToProjects = page.locator(`.inventory .inbox-toolbar a[href="${route}"]`);
  await backToProjects.click();
  await page.getByRole('link', { name: 'Finance App' }).click();
  await page.getByRole('link', { name: 'Dashboard Project', exact: true }).click();
  await page.getByRole('link', { name: 'Proyek Baru' }).waitFor();
  await page.goto(`${origin}${route}/999`);
  await page.getByRole('alert').filter({ hasText: 'Proyek tidak ditemukan.' }).waitFor();
  await page.goto(`${origin}${route}/3`);
  await page.getByRole('heading', { name: 'Proyek Beta', exact: true }).waitFor();
  await page.getByText('No items').waitFor();
  assert.equal(await page.getByRole('button', { name: 'Laptop', exact: true }).count(), 0);
  await backToProjects.click();
  await page.getByRole('link', { name: 'Proyek Alfa' }).click();
  const card = name => page.getByRole('button', { name, exact: true });
  const laptop = card('Laptop');
  const scope = page.getByRole('complementary', { name: 'Laptop' });
  const rail = page.getByRole('navigation', { name: 'Kategori inventaris' });
  await laptop.waitFor();
  await page.getByRole('heading', { name: 'Proyek Alfa (2)' }).waitFor();
  await page.waitForFunction(() => document.querySelector('.inventory-card img')?.naturalWidth > 0);
  if (process.env.GALLERY_SCREENSHOT) await page.screenshot({ path: process.env.GALLERY_SCREENSHOT });
  await rail.getByRole('button', { name: 'Elektronik 1' }).click();
  assert.equal(await card('Multimeter').count(), 0);
  const search = page.getByRole('searchbox');
  await search.fill('missing');
  await page.getByText('No items').waitFor();
  await card('Clear Search').click();
  await laptop.waitFor();
  await rail.getByRole('button', { name: 'All 2' }).click();
  await card('Multimeter').waitFor();
  await card('Filter').click();
  const filter = page.getByRole('dialog', { name: 'Filter' });
  assert.ok(await filter.getByLabel('Nama PIC').isDisabled());
  await filter.getByLabel('Jumlah').fill('1');
  await filter.getByRole('button', { name: 'Done' }).click();
  assert.equal(await laptop.count(), 0);
  await card('Filter').click();
  await filter.getByRole('button', { name: 'Clear' }).click();
  await filter.getByRole('button', { name: 'Done' }).click();
  await laptop.locator('img').click();
  await scope.waitFor();
  await scope.getByText('0007').waitFor();
  await scope.getByRole('button', { name: 'Next' }).click();
  const multimeter = page.getByRole('complementary', { name: 'Multimeter' });
  await multimeter.waitFor();
  assert.equal(await multimeter.getByText('Serial Number').count(), 0);
  await multimeter.getByRole('button', { name: 'Prev' }).click();
  await scope.getByRole('button', { name: 'Close' }).click();
  assert.equal(await laptop.evaluate(element => element === document.activeElement), true);

  const form = page.getByRole('dialog', { name: 'Inventaris Kantor Form' });
  const field = label => form.getByLabel(label, { exact: true });
  const control = name => form.getByRole('button', { name, exact: true });
  const file = (buffer, mimeType = 'image/png') => ({ name: 'inventaris.png', mimeType, buffer });
  await card('Add').click();
  await field('PIC ID *').fill('DRAFT');
  page.once('dialog', dialog => { assert.match(dialog.message(), /Discard changes/); return dialog.dismiss(); });
  await control('Cancel').click();
  assert.equal(await field('PIC ID *').inputValue(), 'DRAFT');
  page.once('dialog', dialog => dialog.accept());
  await page.keyboard.press('Escape');
  await form.waitFor({ state: 'hidden' });
  assert.equal(mutations.length, 0);
  await card('Add').click();
  assert.equal(await field('PIC ID *').inputValue(), '');
  await field('PIC ID *').fill('PIC-10');
  await field('Nama Barang *').fill('Printer Baru');
  await field('Kategori *').selectOption('Elektronik');
  await field('Jumlah *').fill('0');
  await field('Serial Number').fill('000100');
  await field('Keterangan').fill('Ruang 1');
  assert.equal(await field('Nama Project').inputValue(), 'Proyek Alfa');
  await control('Save').click();
  await form.getByRole('alert').filter({ hasText: 'Jumlah' }).waitFor();
  await field('Jumlah *').fill('3');
  await control('Save').click();
  await form.getByRole('alert').filter({ hasText: 'Foto wajib' }).waitFor();
  await field('Foto *').setInputFiles(file(Buffer.alloc(1048577)));
  await form.getByRole('alert').filter({ hasText: '1 MiB' }).waitFor();
  assert.ok(await control('Save').isDisabled());
  assert.equal(mutations.length, 0);
  await field('Foto *').setInputFiles(file(limitPhoto));
  await control('Save').click();
  await card('Printer Baru').click();
  assert.deepEqual(mutations[0].fields, { projectId: '2', picId: 'PIC-10', name: 'Printer Baru', category: 'Elektronik', quantity: '3', serialNumber: '000100', description: 'Ruang 1' });
  assert.deepEqual(mutations[0].bytes, limitPhoto);
  await card('Edit').click();
  assert.equal(await field('Nama PIC').inputValue(), 'Tidak tersedia');
  assert.equal(await field('Nama Project').inputValue(), 'Proyek Alfa');
  assert.ok(await field('Nama Project').getAttribute('readonly') !== null);
  await field('Keterangan').fill('Ruang 2');
  await control('Save').click();
  await form.waitFor({ state: 'hidden' });
  assert.equal(mutations[1].revision, '"1"');
  assert.equal(mutations[1].bytes, undefined);
  assert.deepEqual(photos.get(5), limitPhoto);
  await card('Edit').click();
  await form.locator('input[capture]').setInputFiles(file(replacement));
  await control('Save').click();
  await form.waitFor({ state: 'hidden' });
  assert.equal(mutations[2].revision, '"2"');
  assert.deepEqual(mutations[2].bytes, replacement);
  const photoResponse = await context.request.get(await page.getByRole('img', { name: 'Foto Printer Baru' }).getAttribute('src'));
  assert.deepEqual(await photoResponse.body(), replacement);
  const anonymous = await browser.newContext();
  assert.equal((await anonymous.request.get(`${origin}${route}`, { maxRedirects: 0 })).status(), 303);
  assert.equal((await anonymous.request.get(`${apiOrigin}${apiPath}/5/photo`)).status(), 401);
  await anonymous.close();

  await card('Delete').click();
  const deletion = page.getByRole('dialog', { name: 'Hapus barang?' });
  await deletion.getByRole('button', { name: 'Cancel' }).click();
  assert.equal(mutations.length, 3);
  reject = true;
  // Exercise the stale UI with PATCH before confirming a fresh DELETE.
  await card('Edit').click();
  await control('Save').click();
  await form.getByRole('alert').filter({ hasText: 'sudah berubah' }).waitFor();
  assert.ok(await control('Save').isDisabled());
  await control('Muat ulang data').click();
  await card('Printer Baru').click();
  await card('Delete').click();
  await deletion.getByRole('button', { name: 'Delete' }).click();
  await card('Printer Baru').waitFor({ state: 'hidden' });
  assert.deepEqual(mutations[4], { method: 'DELETE', revision: '"3"' });
  assert.ok(!items.has(5));

  await page.setViewportSize({ width: 375, height: 812 });
  await laptop.click();
  await scope.waitFor();
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
  await scope.getByRole('button', { name: 'Close' }).click();
  await card('Add').click();
  assert.equal(await form.evaluate(element => element.scrollWidth <= element.clientWidth), true);
  await control('Cancel').click();
  role = 'HR';
  await backToProjects.click();
  await page.getByText('Finance App hanya untuk admin dan tim keuangan.').waitFor();
  assert.equal(await laptop.count(), 0);
  assert.equal((await context.request.get(`${origin}${route}`)).status(), 403);
  assert.deepEqual(unexpected, []);
  console.log('Inventory browser fixture passed: shared project creation, project scoping, retry, gallery, filters, detail, discard, upload limits, CRUD, revision recovery, mobile overflow, and role revocation.');
} finally {
  await browser?.close();
  await app?.close();
  await new Promise(resolve => api.close(resolve));
}
