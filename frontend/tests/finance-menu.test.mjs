import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { compile } from 'svelte/compiler';
import { financeMenu } from '../src/lib/finance-menu.ts';

const read = path => readFileSync(new URL(path, import.meta.url), 'utf8');
test('galeri mengikuti urutan kartu REA dan menggunakan route lokal', () => {
  assert.deepEqual(financeMenu.map(({ label }) => label), ['Dashboard Project', 'Pengajuan KAS', 'Pengeluaran KAS', 'Inventaris Kantor', 'Jurnal']);
  assert.equal(new Set(financeMenu.map(({ art }) => art)).size, 5);
  const page = read('../src/routes/finance-app/+page.svelte');
  assert.match(page, /href=\{`\/finance-app\/\$\{item\.slug\}`\}/);
  assert.match(page, /<FinanceArtwork art=\{item\.art\}/);
  compile(page, { generate: 'server' });
  compile(read('../src/lib/components/FinanceArtwork.svelte'), { generate: 'server' });
});
