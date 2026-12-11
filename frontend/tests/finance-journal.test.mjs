import assert from 'node:assert/strict';
import test from 'node:test';
import { groupJournal, journalAmount, journalColumns, journalPayload, journalValues, matchesJournal } from '../src/lib/finance-journal.ts';

const row = { id: 1, revision: 3, uniqueId: 'B-0001', date: '2026-02-28', projectId: 4, projectName: 'Bandung',
  category: 'TEAM', subCategory: 'A', amount: '9007199254740993.01', description: 'Konsumsi' };
const projects = [{ id: 4, name: 'Bandung' }];

test('Journal totals preserve cents and distinguish projects that share a display name', () => {
  const entries = [row, { ...row, id: 2, amount: '0.02' }, { ...row, id: 3, projectId: 5, amount: '0.03' }];
  assert.deepEqual(groupJournal(entries).map(({ id, total }) => [id, total]), [[4, 900719925474099303n], [5, 3n]]);
  assert.equal(journalValues(row).amount, 'Rp 9.007.199.254.740.993,01');
});

test('Journal table uses the observed column order and derives the displayed month', () => {
  assert.deepEqual(journalColumns.map(([, label]) => label), ['Bulan', 'Tanggal', 'Nama Project', 'Kategori', 'Jumlah', 'Keterangan']);
  assert.equal(journalValues(row).month, 'February');
});

test('Journal search and filters combine text, choice and exact money criteria', () => {
  const search = ' KONSUMSI ';
  const filters = { uniqueId: '0001', date: '2026-02-28', month: 'February', project: '4', subCategory: 'A' };
  assert.ok(matchesJournal(row, search, { ...filters, amount: journalValues(row).amount }));
  assert.ok(matchesJournal(row, search, { ...filters, amount: '9007199254740993.01' }));
  assert.ok(!matchesJournal(row, search, { ...filters, amount: '9007199254740993.02' }));
  assert.ok(!matchesJournal(row, search, { ...filters, amount: 'Rp 9.07.199.254.740.993,01' }));
  assert.ok(!matchesJournal(row, search, { ...filters, project: '5' }));
  assert.ok(matchesJournal({ ...row, subCategory: '' }, '', { subCategory: '(empty)' }));
});

test('Journal payload keeps exact values and excludes server and derived fields', () => {
  assert.deepEqual(journalPayload({ ...row, uniqueId: '  B-0001  ', category: 'IJAZAH & SKA', amount: journalValues(row).amount }, projects),
    { uniqueId: 'B-0001', date: row.date, projectId: 4, category: 'IJAZAH & SKA', subCategory: '', amount: row.amount, description: 'Konsumsi' });
});

test('Journal rejects missing or invalid form fields', () => {
  for (const [patch, field] of [
    [{ uniqueId: ' ' }, 'UniqueID'], [{ date: '2026-02-29' }, 'Tanggal'], [{ projectId: 5 }, 'Nama Project'],
    [{ category: 'OTHER' }, 'Kategori'], [{ subCategory: '' }, 'Sub Kategori'], [{ amount: '0.00' }, 'Jumlah'],
    [{ amount: '1e3' }, 'Jumlah'], [{ amount: '12.345' }, 'Jumlah'], [{ amount: '12345678901234567.00' }, 'Jumlah']
  ]) assert.match(journalPayload({ ...row, ...patch }, projects), new RegExp(field));
  assert.equal(journalAmount('Rp 1.000,05'), '1000.05');
});
