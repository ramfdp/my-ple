import { monthFor } from './cash-requests.ts';
import { cents, rupiah } from './finance-dashboard.ts';
import type { FinanceProject } from './finance-projects.ts';

export interface JournalFields {
  uniqueId: string;
  date: string;
  projectId: number;
  category: string;
  subCategory: string;
  amount: string;
  description: string;
}
export type JournalEntry = JournalFields & { id: number; revision: number; projectName: string; picId: string };
export type JournalDraft = Omit<JournalFields, 'projectId'> & { projectId?: number };
export type JournalGroup = { id: number; name: string; total: bigint };

export const categories = ['TEAM', 'OPS DKH + TIM BANDUNG', 'IJAZAH & SKA'] as const;
export const subCategories = ['A'] as const;
export const journalPath = '/finance/journal';
export const journalFilters = [
  ['uniqueId', 'UniqueID', 'text'], ['date', 'Tanggal', 'date'], ['month', 'Bulan', 'select'],
  ['project', 'Nama Project', 'select'], ['category', 'Kategori', 'select'], ['subCategory', 'Sub Kategori', 'select'],
  ['amount', 'Jumlah', 'money'], ['description', 'Keterangan', 'text']
] as const;
export const journalColumns = [journalFilters[2], journalFilters[1], journalFilters[3], journalFilters[4], journalFilters[6], journalFilters[7]];
export type JournalFilters = Partial<Record<typeof journalFilters[number][0], string>>;

export function journalValues(entry: JournalEntry) {
  return { uniqueId: entry.uniqueId, date: entry.date, month: monthFor(entry.date), project: entry.projectName,
    category: entry.category, subCategory: entry.subCategory, amount: rupiah(cents(entry.amount)), description: entry.description };
}

// Accept the exact display format as well as plain decimal input; reject malformed grouping or precision.
export function journalAmount(input: string) {
  const text = input.trim();
  if (/^\d+(?:\.\d{1,2})?$/.test(text)) return text;
  const local = text.replace(/^rp\s*/i, '');
  if (/^(?:\d+|\d{1,3}(?:\.\d{3})+),\d{1,2}$/.test(local)) return local.replaceAll('.', '').replace(',', '.');
  return undefined;
}

export function matchesJournal(entry: JournalEntry, search: string, filters: JournalFilters) {
  const values = journalValues(entry);
  const contains = (value: string, term: string) => value.toLowerCase().includes(term.toLowerCase());
  return contains([...Object.values(values), entry.amount].join(' '), search.trim()) && journalFilters.every(([key, , kind]) => {
    const term = filters[key]?.trim();
    if (!term) return true;
    if (kind === 'money') {
      const amount = journalAmount(term);
      return amount !== undefined && cents(amount) === cents(entry.amount);
    }
    if (key === 'project') return term === String(entry.projectId);
    if (key === 'subCategory' && term === '(empty)') return !entry.subCategory;
    return kind === 'text' ? contains(values[key], term) : values[key] === term;
  });
}

export function groupJournal(entries: JournalEntry[]): JournalGroup[] {
  const groups = new Map<number, JournalGroup>();
  for (const entry of entries) {
    const group = groups.get(entry.projectId) ?? { id: entry.projectId, name: entry.projectName, total: 0n };
    group.total += cents(entry.amount);
    groups.set(entry.projectId, group);
  }
  return [...groups.values()].sort((a, b) => a.name.localeCompare(b.name, 'id') || a.id - b.id);
}

export function journalPayload(draft: JournalDraft, projects: FinanceProject[]): JournalFields | string {
  const uniqueId = draft.uniqueId.trim();
  if (!uniqueId || uniqueId.includes('\0')) return 'Isi UniqueID yang valid.';
  const date = new Date(`${draft.date}T00:00:00Z`);
  if (!/^\d{4}-\d{2}-\d{2}$/.test(draft.date) || draft.date.startsWith('0000-') || !Number.isFinite(date.getTime()) || date.toISOString().slice(0, 10) !== draft.date) return 'Isi Tanggal yang valid.';
  const projectId = draft.projectId;
  if (projectId === undefined || !projects.some(project => project.id === projectId)) return 'Pilih Nama Project.';
  if (!categories.some(category => category === draft.category)) return 'Pilih Kategori.';
  if (draft.category === 'TEAM' && draft.subCategory !== 'A') return 'Pilih Sub Kategori A untuk TEAM.';
  const amount = journalAmount(draft.amount);
  if (!amount || !/^\d{1,16}(?:\.\d{1,2})?$/.test(amount) || cents(amount) <= 0n) return 'Jumlah harus positif dengan maksimal 16 digit dan dua angka desimal.';
  return { uniqueId, date: draft.date, projectId, category: draft.category,
    subCategory: draft.category === 'TEAM' ? draft.subCategory : '', amount, description: draft.description };
}
