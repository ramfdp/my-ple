import test from 'node:test';
import assert from 'node:assert/strict';

const load = async () => import('../src/lib/finance-dashboard.ts');
const expectForm = (actual, expected) => assert.deepEqual(actual.map(({ key, required, disabled }) => `${key}${required ? '*' : disabled ? '!' : ''}`), expected.split(' '));
const sample = { kind: 'out', date: '2025-01-02', sequence: 1, picId: 'PIC-1', item: 'ATK', description: 'Catatan', amount: '9007199254740993.01' };

test('each Add source exposes the observed ordered fields and markers', async () => {
  const { formFields, formTitle, entryItems } = await load();
  assert.equal(typeof formFields, 'function', 'Source-specific fields are not implemented');
  expectForm(formFields('akumulasi', false, 'in'), 'picId* date* sequence* month! kind description* amount* attachment* balance!');
  expectForm(formFields('akumulasi', false, 'out'), 'picId* date* sequence* month! kind item* description* amount* attachment* balance!');
  expectForm(formFields('keluar', false, 'out'), 'date* sequence* month! description* amount* attachment* total! balance!');
  expectForm(formFields('masuk', false, 'in'), 'date* sequence* month! description* amount* attachment* kind total! balance!');
  expectForm(formFields('rekap', false, 'request'), 'picId* date* sequence* month! item* description amount* attachment');
  assert.deepEqual(entryItems, ['ATK','APD','BBM','DAPUR','AIR, LISTRIK, INTERNET, TELEPON','U. PIKET','KONSUMSI RAPAT','KEB. RT','PERBAIKAN & PEMELIHARAAN KENDARAAN','KEBERSIHAN','LEMBUR','LAIN-LAIN']);
  assert.deepEqual(['akumulasi', 'keluar', 'masuk', 'rekap'].map(s => formTitle(s, 'JRC', 2)), ['2. Saldo KAS JRC','Laporan KAS JRC Form','2. Kas Masuk JRC','JRC Form']);
});

test('existing transactions keep source-specific fields without guessing a PIC name', async () => {
  const { formFields, formTitle } = await load();
  assert.equal(typeof formFields, 'function', 'Source-specific fields are not implemented');
  expectForm(formFields('akumulasi', true, 'out'), 'picId* date* sequence* month! kind item* description* amount* attachment* balance!');
  expectForm(formFields('keluar', true, 'out'), 'picName! projectName! date* sequence* month! item* description* amount* attachment* total! balance!');
  expectForm(formFields('masuk', true, 'in'), 'picName! projectName! date* sequence* month! description* amount* attachment* kind total! balance!');
  assert.equal(formTitle('keluar', 'Merapi', 1, 123), '123');
});

test('multipart omits derived fields and an unchanged existing file', async () => {
  const { entryBody, entriesPath } = await load();
  assert.equal(typeof entryBody, 'function', 'Entry multipart encoding is not implemented');
  const body = entryBody('keluar', { ...sample, month: 'ignored', balance: 'ignored', id: 3 });
  assert.deepEqual(Object.fromEntries(body), { ...sample, sequence: '1', source: 'keluar' });
  assert.equal(entriesPath('17', 3), '/finance/projects/17/entries/3');
  assert.equal(entriesPath('1/2'), '/finance/projects/1%2F2/entries');
});

test('attachment validation preserves an old proof, requires new transaction proof, rejects invalid files and keeps requests optional', async () => {
  const { entryError, entryBody } = await load();
  assert.equal(typeof entryError, 'function', 'Entry validation is not implemented');
  const proof = new File(['proof'], 'receipt.pdf', { type: 'application/pdf' });
  const request = { ...sample, kind: 'request', description: '' };
  assert.match(entryError('akumulasi', sample), /Bukti Transaksi/);
  assert.equal(entryError('akumulasi', sample, undefined, true), '');
  assert.equal(entryError('keluar', { ...sample, picId: '', item: '' }, proof), '');
  assert.equal(entryError('rekap', request), '');
  assert.match(entryError('rekap', request, {type:'image/gif', size:50}), /PDF/);
  assert.match(entryError('rekap', request, {type:'image/jpeg', size:2*1024*1024+1}), /2 MiB/);
  assert.equal(entryBody('keluar', sample, proof).get('attachment').name, proof.name);
  assert.match(entryError('akumulasi', { ...sample, kind:'out', item:'' }, proof), /Item Pengeluaran/);
  assert.match(entryError('akumulasi', { ...sample, amount:'1e4' }, proof), /Nominal/);
});

test('validated drafts respect the API calendar, sequence and UTF-8 limits', async () => {
  const { entryError } = await load();
  assert.match(entryError('akumulasi', { ...sample, date:'2025-02-29' }, undefined, true), /Tanggal/);
  assert.match(entryError('akumulasi', { ...sample, sequence:2147483648 }, undefined, true), /Pengajuan Ke-/);
  assert.match(entryError('akumulasi', { ...sample, picId:'é'.repeat(61) }, undefined, true), /PIC ID/);
  assert.match(entryError('akumulasi', { ...sample, description:'é'.repeat(1001) }, undefined, true), /Keterangan/);
  assert.equal(entryError('akumulasi', { ...sample, date:'2024-02-29', picId:'é'.repeat(60) }, undefined, true), '');
});

test('Add uses the local calendar date without shifting it to UTC', async () => {
  const { localDate } = await load();
  assert.equal(localDate(new Date(2025, 0, 2, 0, 15)), '2025-01-02');
});

test('Kas Masuk form accepts either observed Jenis choice', async () => {
  const { entryError, formFields } = await load();
  const outgoing = { ...sample, picId: '' };
  assert.equal(entryError('masuk', outgoing, undefined, true), '');
  assert.ok(formFields('masuk', false, 'out').some(field => field.key === 'item' && field.required));
});
