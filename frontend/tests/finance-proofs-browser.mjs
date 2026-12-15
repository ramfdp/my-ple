import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { createServer as vite } from 'vite';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const project = { id: 2, name: 'Project', image: '' };
const entries = [1, 1, 14, 100].map((sequence, id) => ({
  id: id + 1, sequence, kind: id === 3 ? 'in' : 'out', picId: '007', date: '2026-12-15',
  amount: '10', item: 'Test', description: 'Test', hasAttachment: true, revision: 1
}));
const exports = [];
let origin, app, browser;
const api = createServer((req, res) => {
  const { pathname, searchParams } = new URL(req.url, 'http://localhost');
  res.setHeader('Access-Control-Allow-Origin', origin);
  res.setHeader('Access-Control-Allow-Credentials', 'true');
  res.setHeader('Access-Control-Expose-Headers', 'Content-Disposition');
  if (pathname.endsWith('/export-proofs')) {
    exports.push(req.url);
    const single = searchParams.get('range') === '014';
    res.setHeader('Content-Disposition', 'attachment; filename="' + (single ? '014-15122026.pdf' : 'proofs.zip') + '"');
    res.setHeader('Content-Type', single ? 'application/pdf' : 'application/zip');
    return res.end('proof');
  }
  res.setHeader('Content-Type', 'application/json');
  if (pathname === '/auth/me') return res.end(JSON.stringify({ user: { id: 'fixture', username: 'fixture', name: 'Fixture', role: 'Finance', language: 'en' } }));
  if (pathname.endsWith('/projects/2')) return res.end(JSON.stringify({ project, guest_name: 'Tester' }));
  if (pathname.endsWith('/entries')) return res.end(JSON.stringify({ entries }));
  res.end('{}');
});
await new Promise(resolve => api.listen(0, '127.0.0.1', resolve));
process.env.VITE_API_URL = process.env.FINANCE_AUTH_ORIGIN = 'http://127.0.0.1:' + api.address().port;
try {
  app = await vite({ server: { host: '127.0.0.1', port: 0, hmr: false } });
  await app.listen();
  origin = 'http://127.0.0.1:' + app.httpServer.address().port;
  browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH, headless: true });
  for (const guest of [false, true]) {
    const context = await browser.newContext({ viewport: { width: guest ? 375 : 1360, height: 820 } });
    await context.addCookies([{ name: guest ? 'myhis_guest_2' : 'my_ple_session', value: 'fixture', url: origin }]);
    const page = await context.newPage();
    await page.routeWebSocket('**/ws/notifications', () => {});
    page.setDefaultTimeout(10000);
    page.on('pageerror', console.error);
    await page.goto(origin + (guest ? '/tamu/proyek/2/dashboard-project' : '/finance-app/dashboard-project/2'));
    const open = page.getByRole('button', { name: /Export Bukti/ });
    await open.waitFor();
    assert.equal(await open.count(), 1);
    await page.getByRole('searchbox').fill('no matches');
    await page.locator('.panel-actions').filter({ has: open }).getByText('Filter', { exact: true }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByLabel('Keterangan').fill('no matches');
    await dialog.getByText('Terapkan').click();
    await open.click();
    const input = dialog.getByRole('textbox');
    const submit = dialog.getByRole('button', { name: /Unduh/ });
    for (const value of ['14-1', '0', '1-', 'abc', '2147483648', '100']) {
      await input.fill(value);
      assert(await submit.isDisabled());
    }
    assert.match(await dialog.innerText(), /Bukti tidak ditemukan/);
    for (const range of ['1-14', '014', '1']) {
      if (range !== '1-14') await open.click();
      await input.fill(range);
      if (range === '1-14') {
        assert.match(await dialog.innerText(), /3 bukti ditemukan/);
        assert.match(await dialog.innerText(), /Nomor tidak ditemukan: 2-13/);
      }
      assert(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth));
      const [file] = await Promise.all([page.waitForEvent('download'), submit.click()]);
      assert.equal(file.suggestedFilename(), range === '014' ? '014-15122026.pdf' : 'proofs.zip');
      assert.equal(await file.failure(), null);
      if (range !== '014') {
        assert(await submit.isDisabled());
        await dialog.getByText('Tutup', { exact: true }).click();
      }
      assert.deepEqual(exports.splice(0), ['/' + (guest ? 'guest' : 'finance') + '/projects/2/entries/export-proofs?range=' + range]);
    }
    await context.close();
    console.log(guest ? 'Guest mobile passed' : 'MyHIS desktop passed');
  }
} finally {
  await browser?.close();
  await app?.close();
  api.close();
}
