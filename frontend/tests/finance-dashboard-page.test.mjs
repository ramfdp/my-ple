import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { compile } from 'svelte/compiler';

const route = '../src/routes/finance-app/dashboard-project/ProjectDashboard.svelte';
const source = readFileSync(new URL(route, import.meta.url), 'utf8');

test('only staff can choose a recorded month and export the unfiltered ledger', () => {
  const staffControls = source.match(/\{#if !guest\}([^]*?)\{\/if\}/g) ?? [];
  assert.ok(staffControls.some(block => block.includes('Bulan ekspor') && block.includes('Ekspor Excel (.xlsx)')));
  assert.match(source, /await import\('\$lib\/finance-dashboard-export'\)/);
  assert.match(source, /exportDashboardMonth\(project, entries, month\)/);
});

test('shared recap presents guest decision notes and a visible request count', () => {
  assert.match(source, /decision_note/);
  assert.match(source, /group\.entries\.length/);
});

test('project dashboard mounts backed panels using the scoped entry collection and shared transport', () => {
  assert.match(source, /monthly\(/, 'Monthly panels do not use real entry aggregates');
  assert.match(source, /balances\(/);
  assert.match(source, /entriesPath\(/);
  assert.match(source, /upload<.*>\(/);
  assert.match(source, /download\(/);
  assert.match(source, /method:\s*'DELETE'/);
  const compiled = compile(source, { filename: route, generate: 'client' });
  assert.deepEqual(compiled.warnings, []);
});
