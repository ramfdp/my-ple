import test from 'node:test';
import assert from 'node:assert/strict';
import { writeFile } from 'node:fs/promises';
import { buildDashboardWorkbook, exportDashboardMonth } from '../src/lib/finance-dashboard-export.ts';

const project = { id: 1, code: '0007', name: '=1+1 <contoh>', image: 'SECRET_IMAGE' };
const entry = {id: 1, kind: 'in', picId: '007', date: '2026-11-30', sequence: 1, item: '', description: 'kas awal', amount: '100.25', revision: 2, hasAttachment: true};
const entries = [entry, {...entry, id: 2, date: '2026-12-01', amount: '25', approved_request: { id: 99, pic_id: '001', item: 'ATK', description: 'permintaan', amount: '23.50', date: '2026-12-01', decision_note: '=1+1 <ok>' }}, {...entry, id: 3, kind: 'out', date: '2026-12-02', amount: '10.05'}, {...entry, id: 4, kind:'request', date:'2026-12-03', amount:'3'}, {...entry, id:5, date:'2027-01-01', description:'SECRET_FUTURE'}];
// A detached table needs only these DOM operations; no browser globals in the test runner.
const doc = {createElement(tag) { assert.equal(tag, 'table'); return {rows: [], insertRow() {const row = {cells: [], insertCell() { const cell = {dataset:{}, textContent:''}; this.cells.push(cell); return cell; }}; this.rows.push(row); return row; }}; }};

test('exports five month-scoped panels, typed literal cells and reconciled balances', async () => {
  const blob = buildDashboardWorkbook(project, entries, '2026-12', doc);
  const bytes = Buffer.from(await blob.arrayBuffer());
  assert.equal(bytes.readUInt32LE(0), 0x04034b50);
  const xml = bytes.toString();
  for (const value of ['Rekap Pengajuan KAS','Saldo','Kas Keluar','Kas Masuk','Akumulasi KAS','0007','007','=1+1 &lt;ok&gt;','100.25','115.2','35.05','26.5']) assert.ok(xml.includes(value), value);
  assert.doesNotMatch(xml, /SECRET_|<f>/);
  assert.throws(() => buildDashboardWorkbook(project, [], '2026-13', doc), /Bulan/);
  if (process.env.DASHBOARD_SAMPLE) await writeFile(process.env.DASHBOARD_SAMPLE, bytes);
 });

test('an approved request in a different month contributes only to that month’s recap', async () => {
  const receipt = {...entries[1], date: '2027-01-02'};
  const xml = await buildDashboardWorkbook(project,[receipt],'2026-12',doc).text();
  const sheets = [...xml.matchAll(/<worksheet .*?<\/worksheet>/gs)].map(m => m[0]);
  assert.equal(sheets.length, 5);
  assert.match(sheets[1], /<v>23\.50<\/v>/);
  for (const i of [0,2,3,4]) assert.doesNotMatch(sheets[i], /<v>(23\.50|25\.00)<\/v>/);
});

test('triggers a named workbook download and removes the temporary link', async () => {
  let clicked = false, removed = false;
  const link = {click() {clicked = true;}, remove() {removed = true;}};
  globalThis.document = {createElement: tag => tag === 'a' ? link : doc.createElement(tag), body: {append() {}}};
  try {
    await exportDashboardMonth(project,entries,'2026-12');
    assert.ok(clicked && removed);
    assert.equal(link.download,'Dasbor-Proyek-1-2026-12.xlsx');
    assert.equal((await fetch(link.href)).headers.get('content-type'), 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet');
  } finally {delete globalThis.document;}
});
