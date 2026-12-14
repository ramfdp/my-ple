import test from 'node:test';
import assert from 'node:assert/strict';

const record = (id, kind, date, amount, sequence = id) => ({ id, kind, date, amount, sequence });
const rows = [
  record(3, 'out', '2025-01-02', '0.20'),
  record(2, 'in', '2025-01-02', '0.10'),
  record(1, 'in', '2024-12-31', '9999999999999999.09'),
  record(4, 'request', '2025-01-02', '5.00')
];

const load = () => import('../src/lib/finance-dashboard.ts').catch(error => {
  if (error.code === 'ERR_MODULE_NOT_FOUND') assert.fail('Dashboard metrics are not implemented');
  throw error;
});

test('gross monthly totals group by calendar year without rounding large nominal amounts', async () => {
  const { monthly, rupiah } = await load();
  assert.deepEqual(monthly(rows, 'akumulasi').map(({ month, total }) => [month, total]), [
    ['2024-12', 999999999999999909n], ['2025-01', 30n]
  ]);
  assert.equal(rupiah(999999999999999909n), 'Rp 9.999.999.999.999.999,09');
});

test('monthly decks and internal requests use separate kinds', async () => {
  const { monthly, monthLabel } = await load();
  assert.deepEqual(monthly(rows, 'masuk').map(group => group.entries.map(e => e.id)), [[1], [2]]);
  assert.deepEqual(monthly(rows, 'keluar').map(group => group.total), [20n]);
  assert.deepEqual(monthly(rows, 'rekap').map(group => group.total), [500n]);
  assert.equal(monthLabel('2025-01'), 'Januari 2025');
});

test('rekap projects only already-approved guest requests from the ledger, without posting again', async () => {
  const { monthly, balances } = await load();
  const request = { id: 7, date: '2025-05-30', pic_id: 'PIC-A', item: 'ATK', description: 'Spidol', amount: '20.50', decision_note: 'OK' };
  // Pending and rejected guest requests have no linked ledger row.
  const posted = { ...record(1, 'in', '2025-06-01', '20.50'), approved_request: request };
  const manual = record(2, 'in', '2025-06-01', '5');
  const internal = record(3, 'request', '2025-05-15', '2');
  const ledger = [posted, manual, internal];
  const [may] = monthly(ledger, 'rekap');
  assert.equal(may.total, 2250n);
  assert.deepEqual(may.entries.map(e => e.id), [3, 1]);
  assert.equal(may.entries[1].picId, request.pic_id);
  assert.equal(may.entries[1].approved_request, request);
  assert.equal(monthly(ledger, 'masuk')[0].total, 2550n);
  assert.equal(balances(ledger).at(-1).total, 2550n);
});

test('running saldo includes prior months, skips requests and breaks same-day ties by sequence then id', async () => {
  const { balances, rupiah } = await load();
  const records = [...rows, record(8, 'out', '2025-01-02', '9999999999999999.00', 2)];
  assert.deepEqual(balances(records).map(({ entry, total }) => [entry.id, total]), [
    [1, 999999999999999909n], [2, 999999999999999919n], [8, 19n], [3, -1n]
  ]);
  assert.equal(rupiah(-1n), '−Rp 0,01');
});
