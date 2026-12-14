import assert from 'node:assert/strict';
import test from 'node:test';
import { visibleFeatures } from '../src/lib/navigation.ts';

for (const role of ['Finance', ' FINANCE ', 'Keuangan']) test(`${role}: Finance App setelah Billing pada katalog`, () => {
  const hrefs = visibleFeatures(role).map(item => item.href);
  assert.equal(hrefs.filter(x => x === '/finance-app').length, 1);
  if (hrefs.includes('/billing-documents')) assert.equal(hrefs[hrefs.indexOf('/billing-documents') + 1], '/finance-app');
});
test('Admin opens only cash review', () => {
  assert.deepEqual(visibleFeatures('Admin').map(item => item.href).filter(path => path.startsWith('/finance-app')), ['/finance-app/pengajuan-kas']);
});
for (const role of ['', 'HR', 'Management', 'Project Engineer', 'Finance Viewer']) test(`${role || 'tanpa sesi'}: tidak ada Finance App`, () => {
  assert.ok(!visibleFeatures(role).some(item => item.href === '/finance-app'));
});
