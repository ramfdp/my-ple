import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';

const item = { id: 1, revision: 4, projectId: 2, projectName: 'Alpha', picId: 'PIC-09', name: 'Laptop', category: 'Elektronik', quantity: 2, serialNumber: '0007', description: 'Gudang Utara' };
const tool = { ...item, id: 2, name: 'Multimeter', category: 'Alat Ukur', quantity: 1 };
const other = { ...item, id: 3, projectId: 3, projectName: 'Beta', name: 'Monitor', description: '' };
const route = new URL('../src/routes/finance-app/inventaris-kantor/ProjectInventory.svelte', import.meta.url);
const model = () => import('../src/lib/finance-inventory.ts');

test('Inventaris Kantor opens a project list and uses the gallery for project details', async () => {
  const source = await readFile(route, 'utf8');
  assert.match(await readFile(new URL('+page.svelte', route), 'utf8'), /<ProjectList[\s>]/);
  assert.match(await readFile(new URL('[id]/+page.svelte', route), 'utf8'), /<ProjectInventory[\s>]/);
  assert.match(source, /<h1>\{project\?\.name/);
  assert.ok(source.includes('?projectId=${activeProject.id}'));
  assert.match(source, /groupInventory\(/);
  assert.match(source, /photoUrl\(item\)/);
  assert.doesNotMatch(source, /<table\b/);
});

test('gallery groups by project ID and keeps search and rail counts in sync', async () => {
  const { groupInventory, matchInventory, categoryCounts } = await model();
  const rows = [other, tool, item, { ...item, id: 4, projectId: 5 }];
  const groups = groupInventory(rows);
  assert.deepEqual(groups.map(x => [x.id, x.name, x.items.map(y => y.id)]), [[2, 'Alpha', [2, 1]], [5, 'Alpha', [4]], [3, 'Beta', [3]]]);
  const matches = rows.filter(row => matchInventory(row, ' uTara ', {}));
  assert.equal(categoryCounts(matches).Elektronik, 2);
  assert.equal(categoryCounts(matches)['Alat Ukur'], 1);
  assert.equal(categoryCounts(matches).APD, 0);
  assert.deepEqual(rows.filter(row => matchInventory(row, 'does not exist', {})), []);
});

test('advanced filters combine real fields and use an exact quantity', async () => {
  const { matchInventory } = await model();
  const filters = { picId: '09', name: ' Top ', category: 'Elektronik', quantity: ' 02 ', photo: 'with', description: 'UTARA' };
  assert.equal(matchInventory(item, '0007', filters), true);
  assert.equal(matchInventory(tool, '0007', filters), false);
  assert.equal(matchInventory(item, '', { quantity: '2x' }), false);
  assert.equal(matchInventory(item, '', { quantity: '0' }), false);
  assert.equal(matchInventory(item, '', { photo: 'without' }), false);
});

const photo = new File(['x'], 'item.webp', { type: 'image/webp' });
const form = { projectId: 2, picId: ' PIC-09 ', name: 'Laptop', category: 'Elektronik', quantity: '2', serialNumber: '0007', description: 'Gudang Utara' };

test('Add validates required fields and accepts only positive whole quantities and the observed category order', async () => {
  const { inventoryError, inventoryCategories } = await model();
  assert.deepEqual(inventoryCategories, ['Elektronik', 'Alat Ukur', 'ATK', 'APD', 'Alat Dapur', 'Lainnya', 'Peralatan Kantor', 'Kendaraan']);
  assert.equal(inventoryError(form, photo), '');
  for (const [key, value, label] of [['projectId', undefined, 'Nama Project'], ['picId', ' ', 'PIC ID'], ['name', '', 'Nama Barang'],
    ['category', 'Invalid', 'Kategori'], ['quantity', '0', 'Jumlah'], ['quantity', '1.2', 'Jumlah'], ['quantity', '1e2', 'Jumlah'],
    ['quantity', '2147483648', 'Jumlah'], ['serialNumber', '12A', 'Serial Number']]) {
    assert.match(inventoryError({ ...form, [key]: value }, photo), new RegExp(label));
  }
  assert.equal(inventoryError({ ...form, serialNumber: '', description: '' }, photo), '');
});

test('photo is mandatory on Add and optional on Edit; validation checks type and the exact 1 MiB ceiling', async () => {
  const { inventoryError } = await model();
  assert.match(inventoryError(form), /Foto wajib/);
  assert.equal(inventoryError(form, undefined, true), '');
  for (const type of ['image/jpeg', 'image/png', 'image/webp']) {
    assert.equal(inventoryError(form, { type, size: 1048576 }), '');
    assert.match(inventoryError(form, { type, size: 1048577 }), /1 MiB/);
    assert.match(inventoryError(form, { type, size: 0 }), /1 MiB/);
  }
  assert.match(inventoryError(form, { type: 'image/gif', size: 10 }, true), /JPEG/);
});

test('create sends the selected project and edit omits project and unchanged photo', async () => {
  const { inventoryBody, inventoryRevision } = await model();
  const created = inventoryBody(form, photo);
  assert.deepEqual(Object.fromEntries(created), { ...form, projectId: '2', picId: 'PIC-09', photo });
  const edited = inventoryBody({ ...form, description: '', serialNumber: '' }, undefined, true);
  assert.equal(edited.get('serialNumber'), '');
  assert.equal(edited.get('description'), '');
  for (const key of ['picName', 'photo', 'projectId', 'revision']) assert.equal(edited.has(key), false);
  assert.equal(inventoryBody(form, photo, true).get('photo'), photo);
  assert.deepEqual(inventoryRevision(item), { 'If-Match': '"4"' });
});

test('detail and mutations are wired to the protected project route', async () => {
  const source = await readFile(route, 'utf8');
  for (const label of ['Prev', 'Next', 'Close', 'Edit', 'Delete', 'Discard changes', 'Inventaris Kantor Form']) assert.ok(source.includes(label), label);
  for (const text of ['/finance/projects/', 'inventoryBody(', "'PATCH'", "method: 'DELETE'", 'inventoryRevision(', 'capture="environment"']) assert.ok(source.includes(text), text);
});
