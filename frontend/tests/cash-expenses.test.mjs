import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { entryBody, entryError, formFields, formTitle } from '../src/lib/finance-dashboard.ts';

const shape = fields => fields.map(({ key, required, disabled }) => `${key}${required ? '*' : disabled ? '!' : ''}`).join(' ');
const expense = { id: 8, projectId: 3, projectName: 'Project Alpha', kind: 'out', picId: 'PIC-1', date: '2025-02-02', sequence: 2,
  item: 'ATK', description: 'Perlengkapan', amount: '9007199254740993.01', hasAttachment: true, revision: 6 };

test('Pengeluaran KAS Add requires a project and Edit shows readonly identity and project', () => {
  assert.equal(formTitle('pengeluaran', '', 0), 'Laporan KAS Form');
  assert.equal(shape(formFields('pengeluaran', false, 'in')), 'picId* projectName* date* sequence* month! kind description* amount* attachment*');
  assert.equal(shape(formFields('pengeluaran', true, 'out')), 'uniqueId! picId* picName! projectName! date* sequence* month! kind item* description* amount* attachment*');
});

test('Pengeluaran KAS accepts only real cash entries and preserves unchanged proof', () => {
  assert.equal(entryError('pengeluaran', expense, undefined, true), '');
  assert.match(entryError('pengeluaran', expense), /Bukti Transaksi/);
  assert.match(entryError('pengeluaran', { ...expense, item: '' }, undefined, true), /Item Pengeluaran/);
  assert.match(entryError('pengeluaran', { ...expense, kind: 'request' }, undefined, true), /Jenis/);
  const body = entryBody('pengeluaran', { ...expense, kind: 'in' });
  assert.equal(body.get('source'), 'pengeluaran');
  assert.equal(body.get('item'), '');
  assert.equal(body.get('amount'), expense.amount);
  for (const name of ['attachment', 'projectId', 'revision', 'hasAttachment']) assert.equal(body.has(name), false);
});

test('row search and filters use project and real metadata without inventing names', async () => {
  const { matchesExpense, expenseFilterOptions } = await import('../src/lib/cash-expenses.ts');
  assert.equal(matchesExpense(expense, 'ALPHA', { kind: ['Kas Keluar'], month: 'February', attachment: 'Ada bukti' }), true);
  assert.equal(matchesExpense(expense, 'not-found', {}), false);
  assert.equal(matchesExpense(expense, '', { attachment: '(empty)' }), false);
  assert.equal(matchesExpense(expense, '', { checking: '(empty)', picName: '(empty)', attachmentName: '(empty)' }), true);
  assert.equal(matchesExpense(expense, '', { picName: 'PIC-1' }), false);
  assert.deepEqual(expenseFilterOptions([expense], 'project'), ['Project Alpha']);
  assert.deepEqual(expenseFilterOptions([expense], 'checking'), ['(empty)']);
});

test('Jenis filter combines either transaction type and can be cleared', async () => {
  const { matchesExpense } = await import('../src/lib/cash-expenses.ts');
  const incoming = { ...expense, kind: 'in' };
  assert.equal(matchesExpense(expense, '', { kind: ['Kas Masuk'] }), false);
  assert.equal(matchesExpense(incoming, '', { kind: ['Kas Masuk'] }), true);
  for (const row of [expense, incoming]) {
    assert.equal(matchesExpense(row, '', { kind: ['Kas Masuk', 'Kas Keluar'] }), true);
    assert.equal(matchesExpense(row, '', { kind: [] }), true);
  }
});

test('attachment name filter uses available API metadata only', async () => {
  const { matchesExpense, expenseFilterOptions } = await import('../src/lib/cash-expenses.ts');
  const named = { ...expense, attachmentName: 'lampiran.pdf' };
  assert.deepEqual(expenseFilterOptions([expense, named], 'attachmentName'), ['(empty)', 'lampiran.pdf']);
  assert.equal(matchesExpense(named, '', { attachmentName: 'lampiran.pdf' }), true);
  assert.equal(matchesExpense(expense, '', { attachmentName: 'lampiran.pdf' }), false);
});

test('the guarded finance route uses the project-scoped inbox and per-project entry actions', async () => {
  const url = new URL('../src/routes/finance-app/pengeluaran-kas/ProjectExpenses.svelte', import.meta.url);
  const source = await readFile(url, 'utf8');
  assert.match(source, /\/finance\/cash-expenses/);
  assert.ok(source.includes('?projectId=${activeProject.id}'));
  assert.match(source, /entryBody\(source,/);
  assert.match(source, /If-Match/);
  assert.match(source, /\.\.\/pengajuan-kas\/inbox\.css/);
});
