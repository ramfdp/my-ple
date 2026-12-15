// From frontend/: PLAYWRIGHT_MODULE=<playwright-core> CHROMIUM_PATH=<chrome> node tests/finance-journal-browser.mjs
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { createServer as vite } from 'vite';

const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const route = '/finance-app/jurnal';
let publicSubmission = false;
const path = '/finance/journal';
const projects = [{ id: 2, name: 'Proyek Alfa' }, { id: 3, name: 'Proyek Beta' }];
const first = { id: 1, revision: 1, uniqueId: 'alfa1', date: '2026-03-12', projectId: 2, projectName: 'Proyek Alfa', category: 'TEAM', subCategory: 'A', amount: '9007199254740993.01', description: 'Buku' };
const entries = new Map([[1, first], [2, { ...first, id: 2, uniqueId: 'alfa2', amount: '0.02', description: 'Pulpen' }], [3, { ...first, id: 3, uniqueId: 'beta1', projectId: 3, projectName: 'Proyek Beta', amount: '5.00' }]]);
const writes = [], unexpected = [];
let role = 'Finance', origin, stale = false;
const api = createServer(async (req, res) => {
  const { pathname, searchParams } = new URL(req.url, 'http://127.0.0.1');
  const send = (status, data) => res.writeHead(status, { 'Content-Type': 'application/json' }).end(data === undefined ? undefined : JSON.stringify(data));
  if (req.headers.origin) {
    res.setHeader('Access-Control-Allow-Origin', origin);
    res.setHeader('Access-Control-Allow-Credentials', 'true');
  }
  if (req.method === 'OPTIONS') {
    res.setHeader('Access-Control-Allow-Methods', 'GET, POST, PATCH, DELETE');
    res.setHeader('Access-Control-Allow-Headers', 'Content-Type, If-Match');
    return send(204);
  }
  if (pathname === '/public/cash-requests' && req.method === 'POST') {
    const form = await new Response(req, { headers: req.headers }).formData();
    assert.equal(form.get('projectId'), '2');
    publicSubmission = true;
    return send(201, { status: 'received' });
  }
  if (!req.headers.cookie?.split('; ').includes('my_ple_session=journal-fixture')) return send(401, {});
  if (pathname === '/auth/me') return send(200, { user: { id: 'fixture', username: 'fixture', name: 'Fixture', role, language: 'en' } });
  if (pathname === '/desktop-push' && req.method === 'GET') return send(200, { publicKey: '' });
  if (pathname === '/notifications/stream') return send(204);
  if (pathname.startsWith('/notifications')) return send(200, { notifications: [], unreadCount: 0 });
  if (role !== 'Finance') return send(403, {});
  if (pathname === '/finance/projects' && req.method === 'GET') return send(200, { projects });
  if (pathname.startsWith('/finance/projects/')) {
    const project = projects.find(row => String(row.id) === pathname.split('/').at(-1));
    return project ? send(200, { project }) : send(404, {});
  }
  if (pathname === '/finance/cash-requests') {
    assert.equal(searchParams.get('projectId'), '2');
    return send(200, { requests: [] });
  }
  if (pathname === '/finance/cash-expenses') {
    assert.equal(searchParams.get('projectId'), '3');
    return send(200, { entries: [] });
  }
  if (pathname === path && req.method === 'GET') {
    const projectId = Number(searchParams.get('projectId'));
    assert.ok(projectId);
    return send(200, { entries: [...entries.values()].filter(entry => entry.projectId === projectId) });
  }
  try {
    const creating = req.method === 'POST';
    const id = creating ? 4 : Number(pathname.split('/')[3]);
    const previous = entries.get(id);
    assert.equal(pathname, creating ? path : `${path}/${id}`);
    const revision = req.headers['if-match'];
    assert.equal(revision, creating ? undefined : `"${previous.revision}"`);
    if (req.method === 'DELETE') {
      writes.push({ method: req.method, revision });
      entries.delete(id);
      return send(204);
    }
    assert.ok(creating || req.method === 'PATCH');
    assert.match(req.headers['content-type'], /^application\/json/);
    const fields = await new Response(req).json();
    writes.push({ method: req.method, revision, fields });
    if ([...entries.values()].some(row => row.id !== id && row.uniqueId === fields.uniqueId)) return send(409, {});
    if (stale) { stale = false; entries.set(id, { ...previous, revision: previous.revision + 1 }); return send(412, {}); }
    const entry = { id, revision: (previous?.revision ?? 0) + 1, ...fields, projectName: projects.find(p => p.id === fields.projectId).name };
    entries.set(id, entry);
    return send(creating ? 201 : 200, { entry });
  } catch (error) { unexpected.push(error); return send(500, {}); }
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
  assert.equal((await context.request.get(`${origin}${route}`, { maxRedirects: 0 })).status(), 303);
  await context.addCookies([{ name: 'my_ple_session', value: 'journal-fixture', url: origin }]);
  const page = await context.newPage();
  await page.routeWebSocket('**/ws/notifications', () => {});
  page.setDefaultTimeout(6500);
  page.on('pageerror', error => unexpected.push(error));
  const button = (scope, name) => scope.getByRole('button', { name, exact: true });
  const chart = page.getByRole('region', { name: 'Statistik Jurnal' });
  const ledger = page.getByRole('region', { name: 'Tabel Jurnal' });
  const group = name => ledger.getByRole('button', { name: new RegExp(name) });
  const filter = page.getByRole('dialog', { name: 'Filter' });
  const search = page.getByRole('searchbox');
  const form = page.getByRole('dialog', { name: 'Jurnal Form' });
  const field = name => form.getByLabel(name, { exact: true });
  const detail = page.getByRole('complementary', { name: 'Detail Jurnal' });
  const edit = name => button(form, name);

  assert.equal((await page.goto(`${origin}${route}`)).status(), 200);
  await page.getByRole('link', { name: 'Proyek Beta' }).click();
  await chart.getByText('Proyek Beta', { exact: true }).waitFor();
  assert.equal(await chart.getByText('Proyek Alfa', { exact: true }).count(), 0);
  await page.getByRole('link', { name: 'Jurnal', exact: true }).click();
  await page.getByRole('link', { name: 'Proyek Alfa' }).click();
  await chart.getByText('SUM Jumlah', { exact: true }).waitFor();
  await group('Proyek Alfa').waitFor();
  const initialAlfa = await group('Proyek Alfa').innerText();
  assert.match(initialAlfa.replace(/\D/g, ''), /900719925474099303/);
  if (process.env.JOURNAL_SCREENSHOT) await page.screenshot({ path: process.env.JOURNAL_SCREENSHOT });
  await button(chart, 'Expand').click();
  assert.equal(await ledger.count(), 0);
  await button(chart, 'Collapse').click();
  await button(chart, 'Filter').click();
  assert.deepEqual(await filter.locator('label').allTextContents().then(labels => labels.map(label => label.trim())),
    ['UniqueID', 'Tanggal', 'Bulan', 'Nama Project', 'Kategori', 'Sub Kategori', 'Jumlah', 'Keterangan']);
  await filter.getByLabel('Jumlah', { exact: true }).fill('0.02');
  await button(filter, 'Done').click();
  assert.match(await chart.getByRole('listitem').innerText(), /Rp 0,02/);
  assert.equal(await chart.getByText('Proyek Beta', { exact: true }).count(), 0);
  assert.equal(await group('Proyek Alfa').innerText(), initialAlfa);
  await search.fill('missing');
  await ledger.getByText('No items', { exact: true }).waitFor();
  await button(page, 'Reset Dashboard').click();
  assert.equal(await chart.getByText('Proyek Beta', { exact: true }).count(), 0);
  await group('Proyek Alfa').click();
  assert.deepEqual(await ledger.getByRole('columnheader').allTextContents(), ['Bulan', 'Tanggal', 'Nama Project', 'Kategori', 'Jumlah', 'Keterangan']);
  const money = await ledger.getByRole('cell', { name: /9007199254740993|9[.,]007/ }).innerText();
  const cell = ledger.getByRole('cell', { name: 'Buku', exact: true });
  await cell.scrollIntoViewIfNeeded();
  const box = await cell.boundingBox();
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
  await detail.getByText('alfa1', { exact: true }).waitFor();
  await button(detail, 'Next').click();
  await detail.getByText('alfa2', { exact: true }).waitFor();
  await button(detail, 'Prev').click();
  await detail.getByText('alfa1', { exact: true }).waitFor();
  await button(detail, 'Close').click();
  await button(ledger, 'Filter').click();
  await filter.getByLabel('Jumlah', { exact: true }).fill('Rp 9.07,01');
  await button(filter, 'Done').click();
  await ledger.getByText('No items', { exact: true }).waitFor();
  await button(ledger, 'Filter').click();
  await filter.getByLabel('Nama Project', { exact: true }).selectOption('2');
  await filter.getByLabel('Jumlah', { exact: true }).fill(money);
  await button(filter, 'Done').click();
  await ledger.getByRole('cell', { name: 'Buku', exact: true }).waitFor();
  assert.equal(await ledger.getByRole('cell', { name: 'Pulpen' }).count(), 0);
  await button(ledger, 'Expand').click();
  await button(ledger, 'Select Items').click();
  await ledger.getByRole('checkbox').check();
  await ledger.getByText('1 dipilih').waitFor();
  await button(ledger, 'Cancel Selection').click();
  assert.equal(writes.length, 0);
  await button(page, 'Reset Dashboard').click();

  await button(chart, 'Add').click();
  assert.match(await field('UniqueID').inputValue(), /^[0-9a-f]{8}$/);
  assert.match(await field('Tanggal').inputValue(), /^\d{4}-\d{2}-\d{2}$/);
  assert.ok(await field('Bulan').getAttribute('readonly') !== null);
  await field('UniqueID').fill('new-id');
  page.once('dialog', async dialog => { assert.match(dialog.message(), /Discard/); await dialog.dismiss(); });
  await edit('Cancel').click();
  assert.equal(await field('UniqueID').inputValue(), 'new-id');
  page.once('dialog', dialog => dialog.accept());
  await page.keyboard.press('Escape');
  await form.waitFor({ state: 'hidden' });
  assert.equal(writes.length, 0);

  await button(ledger, 'Add').click();
  await field('UniqueID').fill('alfa1');
  await field('Tanggal').fill('2026-02-02');
  assert.match(await field('Bulan').inputValue(), /^Feb/);
  assert.equal(await field('Nama Project').inputValue(), 'Proyek Alfa');
  assert.deepEqual(await field('Kategori').locator('option').allTextContents(), ['Pilih…', 'TEAM', 'OPS DKH + TIM BANDUNG', 'IJAZAH & SKA']);
  await field('Kategori').selectOption('TEAM');
  await field('Jumlah').fill('12.345');
  await edit('Save').click();
  await form.getByRole('alert').filter({ hasText: 'Sub Kategori' }).waitFor();
  await field('Sub Kategori').selectOption('A');
  await edit('Save').click();
  await form.getByRole('alert').filter({ hasText: 'Jumlah' }).waitFor();
  await field('Jumlah').fill('12.30');
  await edit('Save').click();
  await form.getByRole('alert').filter({ hasText: 'UniqueID' }).waitFor();
  await field('UniqueID').fill('new-id');
  await edit('Save').click();
  await form.waitFor({ state: 'hidden' });
  assert.deepEqual(writes[1], { method: 'POST', revision: undefined, fields: { uniqueId: 'new-id', date: '2026-02-02', projectId: 2, category: 'TEAM', subCategory: 'A', amount: '12.30', description: '' } });

  await button(ledger, 'Expand').click();
  await button(ledger, 'Lihat detail new-id').click();
  await button(detail, 'Edit').click();
  assert.equal(await field('Nama Project').inputValue(), 'Proyek Alfa');
  await field('Kategori').selectOption('IJAZAH & SKA');
  assert.equal(await field('Sub Kategori').count(), 0);
  await edit('Save').click();
  await form.waitFor({ state: 'hidden' });
  assert.deepEqual(writes[2], { method: 'PATCH', revision: '"1"', fields: { ...writes[1].fields, projectId: 2, category: 'IJAZAH & SKA', subCategory: '' } });
  stale = true;
  await button(detail, 'Edit').click();
  await edit('Save').click();
  await form.getByRole('alert').filter({ hasText: 'sudah berubah' }).waitFor();
  assert.ok(await edit('Save').isDisabled());
  await edit('Muat ulang data').click();
  await form.waitFor({ state: 'hidden' });
  await button(detail, 'Delete').click();
  const deletion = page.getByRole('dialog', { name: 'Hapus jurnal?' });
  await button(deletion, 'Cancel').click();
  assert.equal(writes.length, 4);
  await button(detail, 'Delete').click();
  await button(deletion, 'Delete').click();
  await button(ledger, 'Lihat detail new-id').waitFor({ state: 'hidden' });
  assert.deepEqual(writes[4], { method: 'DELETE', revision: '"3"' });
  assert.ok(!entries.has(4));

  await page.setViewportSize({ width: 375, height: 812 });
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  await page.goto(`${origin}/finance-app/pengeluaran-kas`);
  await page.getByRole('link', { name: 'Proyek Beta' }).click();
  await page.getByRole('heading', { name: 'Proyek Beta', exact: true }).waitFor();
  await page.getByText('No items').waitFor();
  await page.goto(`${origin}/finance-app/pengajuan-kas`);
  await page.getByRole('link', { name: 'Proyek Alfa' }).waitFor();
  assert.equal(await page.getByText('Tanpa proyek').count(), 0);
  assert.equal(await page.locator('.feature-content a[href="/finance-app"]').count(), 1);
  await page.locator('.page-back a').click();
  await page.waitForURL(origin + '/finance-app');
  await page.goto(origin + '/finance-app/pengajuan-kas');
  await page.getByRole('link', { name: 'Proyek Alfa' }).click();
  await page.getByRole('heading', { name: 'Proyek Alfa', exact: true }).waitFor();
  await page.getByText('No items').waitFor();
  const add = page.locator('a[href^="/form/pengajuan-kas"]');
  assert.equal(await add.getAttribute('href'), '/form/pengajuan-kas?projectId=2');
  await page.goto(new URL(await add.getAttribute('href'), origin).href);
  await page.locator('[name="picId"]').fill('PIC-1');
  await page.locator('[name="date"]').fill('2026-02-02');
  await page.locator('[name="sequence"]').fill('1');
  await page.locator('[name="item"]').fill('ATK');
  await page.locator('[name="amount"]').fill('1000');
  await Promise.all([
    page.waitForResponse(response => response.url().endsWith('/public/cash-requests') && response.status() === 201),
    page.locator('button[type="submit"]').click()
  ]);
  assert.ok(publicSubmission);
  await page.goto(`${origin}${route}/2`);
  await chart.getByText('SUM Jumlah', { exact: true }).waitFor();
  role = 'HR';
  await page.getByRole('link', { name: 'Jurnal', exact: true }).click();
  await page.getByText('Anda tidak memiliki akses ke halaman ini.').waitFor();
  assert.equal(await chart.count(), 0);
  assert.equal((await context.request.get(`${origin}${route}`)).status(), 403);
  assert.deepEqual(unexpected, []);
  console.log('Journal browser fixture passed: dashboard, exact filters/aggregation, drilldown, selection, drafts, CRUD, revision recovery, mobile, and role revocation.');
} finally {
  await browser?.close();
  await app?.close();
  await new Promise(resolve => api.close(resolve));
}
