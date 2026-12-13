import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { compile } from 'svelte/compiler';
import { financeMenu } from '../src/lib/finance-menu.ts';

const read = path => readFileSync(new URL(path, import.meta.url), 'utf8');
test('galeri mengikuti urutan kartu REA dan menggunakan route lokal', () => {
  assert.deepEqual(financeMenu.map(({ label }) => label), ['Dashboard Project', 'Pengajuan KAS', 'Pengeluaran KAS', 'Inventaris Kantor', 'Jurnal']);
  for (const { slug } of financeMenu) {
    const bytes = readFileSync(new URL(`../static/finance-app/${slug}.webp`, import.meta.url));
    assert.equal(bytes.toString('ascii', 0, 4), 'RIFF');
    assert.equal(bytes.toString('ascii', 8, 12), 'WEBP');
  }
  const page = read('../src/routes/finance-app/FinanceGallery.svelte');
  assert.match(page, /href=\{`\$\{base\}\/\$\{item\.slug\}`\}/);
  assert.match(page, /<img src=\{asset\(`\/finance-app\/\$\{item\.slug\}\.webp`\)\} alt=""/);
  compile(page, { generate: 'server' });
});
