import { formatInboxAmount, monthFor } from './cash-requests.ts';
import { kindLabels, type Entry } from './finance-dashboard.ts';

export type CashExpense = Entry & { projectId: number; projectName: string; attachmentName?: string };

export const expenseColumns = [
  ['project', 'Nama Project'], ['month', 'Bulan'], ['sequence', 'Pengajuan Ke-'], ['date', 'Tanggal'],
  ['item', 'Item Pengeluaran'], ['description', 'Keterangan'], ['amount', 'Nominal']
] as const;
export const expenseFilters = [
  ['picId', 'PIC ID', 'text'], ['picName', 'Nama PIC', 'select'], ['project', 'Nama Project', 'select'],
  ['date', 'Tanggal', 'date'], ['sequence', 'Pengajuan Ke-', 'numeric'], ['month', 'Bulan', 'select'],
  ['kind', 'Jenis', 'choices'], ['item', 'Item Pengeluaran', 'select'], ['description', 'Keterangan', 'text'],
  ['attachment', 'Bukti Transaksi', 'select'], ['checking', 'Checking', 'select'], ['attachmentName', 'Nama Bukti Transaksi', 'select']
] as const;
type FilterKey = typeof expenseFilters[number][0];
export type ExpenseFilter = Partial<Record<Exclude<FilterKey, 'kind'>, string>> & { kind?: string[] };
const EMPTY = '(empty)';
const HAS_PROOF = 'Ada bukti';
const contains = (value: string, term: string) => value.toLowerCase().includes(term.trim().toLowerCase());

export function expenseValues(row: CashExpense): Record<FilterKey | 'amount', string> {
  return {
    picId: row.picId, picName: '', project: row.projectName, date: row.date, sequence: String(row.sequence),
    month: monthFor(row.date), kind: kindLabels[row.kind], item: row.item, description: row.description,
    amount: formatInboxAmount(row.amount), attachment: row.hasAttachment ? HAS_PROOF : '', checking: '', attachmentName: row.attachmentName ?? ''
  };
}

export function expenseFilterOptions(rows: CashExpense[], key: FilterKey) {
  switch (key) {
    case 'picName': case 'checking': return [EMPTY];
    case 'attachment': return [HAS_PROOF, EMPTY];
    case 'kind': return [kindLabels.out, kindLabels.in, EMPTY];
    default: return [...new Set(rows.map(row => expenseValues(row)[key] || EMPTY))].sort();
  }
}

export function matchesExpense(row: CashExpense, search: string, filters: ExpenseFilter) {
  const values = expenseValues(row);
  return contains([...Object.values(values), row.amount].join(' '), search)
    && expenseFilters.every(([key, , type]) => {
      if (key === 'kind') return !filters.kind?.length || filters.kind.includes(values.kind || EMPTY);
      const term = filters[key]?.trim();
      if (!term) return true;
      if (type === 'text') return contains(values[key], term);
      if (type === 'numeric') return /^\d+$/.test(term) && Number(term) === row.sequence;
      return term === (values[key] || EMPTY);
    });
}
