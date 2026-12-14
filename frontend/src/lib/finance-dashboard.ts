export { items as entryItems } from './cash-requests.ts';
import { items } from './cash-requests.ts';

export type EntryKind = 'in' | 'out' | 'request';
export type Source = 'akumulasi' | 'keluar' | 'masuk' | 'rekap' | 'pengeluaran';
export interface Entry {
  id: number;
  kind: EntryKind;
  picId: string;
  date: string;
  sequence: number;
  item: string;
  description: string;
  amount: string;
  hasAttachment: boolean;
  revision: number;
  approved_request?: { id: number; pic_id: string; item: string; description: string; amount: string; date: string; decision_note?: string | null } | null;
}

export function cents(amount: string) {
  const [whole, decimal = ''] = amount.split('.');
  return BigInt(whole) * 100n + BigInt(decimal.padEnd(2, '0'));
}

const numbers = new Intl.NumberFormat('id-ID');
const monthNames = new Intl.DateTimeFormat('id-ID', { month: 'long', year: 'numeric', timeZone: 'UTC' });
export function rupiah(amount: bigint) {
  const absolute = amount < 0n ? -amount : amount;
  return `${amount < 0n ? '−' : ''}Rp ${numbers.format(absolute / 100n)},${String(absolute % 100n).padStart(2, '0')}`;
}

export function monthLabel(month: string) {
  if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(month)) return '';
  return monthNames.format(new Date(`${month}-01T00:00:00Z`));
}

export function localDate(date = new Date()) {
  return `${String(date.getFullYear()).padStart(4, '0')}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`;
}

function matchesSource(kind: EntryKind, source: Source) {
  if (source === 'akumulasi' || source === 'pengeluaran') return kind !== 'request';
  return kind === ({ keluar: 'out', masuk: 'in', rekap: 'request' } as const)[source];
}

function ordered(entries: Entry[]) {
  return entries.slice().sort((a, b) => a.date.localeCompare(b.date) || a.sequence - b.sequence || a.id - b.id);
}

export function recapEntry(entry: Entry): Entry {
  const request = entry.approved_request;
  if (entry.kind !== 'in' || !request) return entry;
  return { ...entry, kind: 'request', picId: request.pic_id, item: request.item, description: request.description,
    amount: request.amount, date: request.date, hasAttachment: false };
}

export function monthly(entries: Entry[], source: Source) {
  const groups = new Map<string, { month: string; total: bigint; entries: Entry[] }>();
  for (const entry of ordered(source === 'rekap' ? entries.map(recapEntry) : entries)) {
    if (!matchesSource(entry.kind, source)) continue;
    const month = entry.date.slice(0, 7);
    const group = groups.get(month) ?? { month, total: 0n, entries: [] };
    group.total += cents(entry.amount);
    group.entries.push(entry);
    groups.set(month, group);
  }
  return [...groups.values()];
}

export function balances(entries: Entry[]) {
  let total = 0n;
  return ordered(entries).filter(entry => entry.kind !== 'request').map(entry => {
    total += (entry.kind === 'in' ? 1n : -1n) * cents(entry.amount);
    return { entry, total };
  });
}

export const kindLabels = { in: 'Kas Masuk', out: 'Kas Keluar', request: 'Pengajuan KAS' } as const;
export const attachmentAccept = 'application/pdf,image/png,image/jpeg';
export const maxSequence = 2147483647;
const utf8 = new TextEncoder();
export type Draft = Pick<Entry, 'picId' | 'date' | 'item' | 'description' | 'amount'> & {
  kind: EntryKind | '';
  sequence: number | undefined;
};

const labels = {
  uniqueId: 'UniqueID', picId: 'PIC ID', picName: 'Nama PIC', projectName: 'Nama Project', date: 'Tanggal',
  sequence: 'Pengajuan Ke-', month: 'Bulan', kind: 'Jenis', item: 'Item Pengeluaran',
  description: 'Keterangan', amount: 'Nominal', attachment: 'Bukti Transaksi', total: 'Total', balance: 'Saldo'
};
type FieldKey = keyof typeof labels;

export function formFields(source: Source, editing: boolean, kind: Draft['kind']) {
  const field = (key: FieldKey, required = false, disabled = false, label = labels[key]) => ({ key, label, required, disabled });
  if (source === 'pengeluaran') return [
    ...(editing ? [field('uniqueId', false, true)] : []), field('picId', true),
    ...(editing ? [field('picName', false, true), field('projectName', false, true)] : [field('projectName', true)]),
    field('date', true), field('sequence', true), field('month', false, true), field('kind'),
    ...(kind === 'out' ? [field('item', true)] : []), field('description', true), field('amount', true), field('attachment', true)
  ];
  const request = source === 'rekap';
  const deck = source === 'keluar' || source === 'masuk';
  return [
    ...(!deck ? [field('picId', true)] : editing ? [field('picName', false, true), field('projectName', false, true)] : []),
    field('date', true), field('sequence', true), field('month', false, true),
    ...(source === 'akumulasi' ? [field('kind')] : []),
    ...(request ? [field('item', true, false, 'Item Kebutuhan')]
      : (kind === 'out' && (source !== 'keluar' || editing)) ? [field('item', true)] : []),
    field('description', !request), field('amount', true), field('attachment', !request, false, request ? 'Lampiran' : 'Bukti Transaksi'),
    ...(source === 'masuk' ? [field('kind')] : []),
    ...(deck ? [field('total', false, true, `Total ${source === 'masuk' ? 'Kas Masuk' : 'Kas Keluar'}`)] : []),
    ...(!request ? [field('balance', false, true)] : [])
  ];
}

export function formTitle(source: Source, name: string, projectId: number, entryId?: number) {
  return {
    akumulasi: `${projectId}. Saldo KAS ${name}`,
    keluar: entryId === undefined ? `Laporan KAS ${name} Form` : String(entryId),
    masuk: `${projectId}. Kas Masuk ${name}`,
    rekap: `${name} Form`,
    pengeluaran: entryId === undefined ? 'Laporan KAS Form' : String(entryId)
  }[source];
}

export function entryError(source: Source, draft: Draft, attachment?: Pick<File, 'type' | 'size'>, hasExisting = false, editing = false) {
  if (!draft.kind || !(matchesSource(draft.kind, source) || (source === 'masuk' && draft.kind === 'out'))) return 'Pilih Jenis transaksi.';
  const date = new Date(`${draft.date}T00:00:00Z`);
  if (!/^\d{4}-\d{2}-\d{2}$/.test(draft.date) || draft.date.startsWith('0000-') || !Number.isFinite(date.getTime()) || date.toISOString().slice(0, 10) !== draft.date) return 'Isi Tanggal yang valid.';
  if (draft.sequence === undefined || !Number.isInteger(draft.sequence) || draft.sequence < 1 || draft.sequence > maxSequence) return 'Pengajuan Ke- harus bilangan bulat positif yang valid.';
  if (!/^\d{1,16}(?:\.\d{1,2})?$/.test(draft.amount.trim()) || cents(draft.amount.trim()) <= 0n) return 'Nominal harus positif dengan maksimal dua angka desimal.';
  if (attachment && (!attachmentAccept.split(',').includes(attachment.type) || !attachment.size || attachment.size > 2 * 1024 * 1024)) return 'Gunakan file PDF, PNG, atau JPEG yang tidak kosong dan maksimal 2 MiB.';
  if (utf8.encode(draft.picId.trim()).length > 120) return 'PIC ID melebihi batas panjang.';
  if (utf8.encode(draft.description.trim()).length > 2000) return 'Keterangan melebihi batas panjang.';
  for (const field of formFields(source, editing, draft.kind)) {
    if (!field.required) continue;
    if (field.key === 'item' && !items.includes(draft.item)) return `Pilih ${field.label} dari daftar.`;
    if (field.key === 'attachment' && !attachment && !hasExisting) return `Tambahkan ${field.label}.`;
    if ((field.key === 'picId' || field.key === 'description') && !draft[field.key].trim()) return `Isi ${field.label}.`;
  }
  return '';
}

export function entriesPath(projectId: string, entryId?: number, guest = false) {
  return `/${guest ? 'guest' : 'finance'}/projects/${encodeURIComponent(projectId)}/entries${entryId === undefined ? '' : `/${entryId}`}`;
}

export function entryBody(source: Source, draft: Draft, attachment?: File) {
  const body = new FormData();
  body.set('source', source);
  for (const name of ['kind', 'picId', 'date', 'sequence', 'item', 'description', 'amount'] as const) {
    body.set(name, source === 'pengeluaran' && name === 'item' && draft.kind === 'in' ? '' : String(draft[name] ?? '').trim());
  }
  if (attachment) body.set('attachment', attachment);
  return body;
}
