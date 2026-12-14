export const PUBLIC_CASH_FORM = '/form/pengajuan-kas';
export const inboxColumns = [
 { key:'project', label:'Nama Project' }, { key:'month', label:'Bulan' },
 { key:'sequence', label:'Pengajuan Ke-' }, { key:'item', label:'Item Kebutuhan' },
 { key:'amount', label:'Nominal' }, { key:'description', label:'Keterangan' }
] as const;
export type InboxFilter = Partial<Record<'picId'|'date'|'sequence'|'month'|'item'|'description'|'amount'|'attachment', string>>;
export const items = ["ATK", "APD", "BBM", "DAPUR", "AIR, LISTRIK, INTERNET, TELEPON", "U. PIKET", "KONSUMSI RAPAT", "KEB. RT", "PERBAIKAN & PEMELIHARAAN KENDARAAN", "KEBERSIHAN", "LEMBUR", "LAIN-LAIN"];
export type ReviewStatus = 'pending' | 'approved' | 'rejected';
export const reviewLabels = { pending: 'Pending', approved: 'ACC', rejected: 'Tidak ACC' };
export interface CashRequest {
 revision:number; projectId?:number | null; status?:ReviewStatus; decision_note?:string;
 id:number; picId:string; date:string; sequence:number; item:string; description:string;
 amount:string; month:string; hasAttachment:boolean;
}
export function monthFor(date:string) {
 const month = Number(date.slice(5,7));
 return month >= 1 && month <= 12 ? new Intl.DateTimeFormat('en', {month:'long',timeZone:'UTC'}).format(Date.UTC(2000, month-1, 1)) : '';
}
const inboxNumber = new Intl.NumberFormat('en-US');
export function formatInboxAmount(value:string) {
 if (!/^\d+(?:\.\d{1,2})?$/.test(value)) return '—';
 const [whole, fraction=''] = value.split('.');
 return `Rp${inboxNumber.format(BigInt(whole))}.${fraction.padEnd(2,'0')}`;
}
export function matchesCashRequest(row:CashRequest, search:string, filter:InboxFilter) {
 const contains = (value:string, term:string) => value.toLowerCase().includes(term.trim().toLowerCase());
 const amount = filter.amount?.trim().replace(/^rp\s*/i,'') ?? '';
 const validAmount = /^(?:\d+|\d{1,3}(?:,\d{3})+)(?:\.\d{1,2})?$/.test(amount);
 return contains([row.picId,row.item,row.date,row.month,row.sequence,row.amount,formatInboxAmount(row.amount),row.description].join(' '), search)
  && (!filter.picId || contains(row.picId,filter.picId)) && (!filter.date || filter.date === row.date)
  && (!filter.sequence || Number(filter.sequence) === row.sequence) && (!filter.month || filter.month === row.month)
  && (!filter.item || filter.item === row.item) && (!filter.description || contains(row.description,filter.description))
  && (!filter.amount?.trim() || (validAmount && formatInboxAmount(amount.replaceAll(',','')) === formatInboxAmount(row.amount)))
  && (!filter.attachment || row.hasAttachment === (filter.attachment === 'yes'));
}
export function validationError({ item, amount, attachment }: {item:string;amount:string;attachment?:Pick<File,'type'|'size'>}) {
 if (!items.includes(item)) return 'Pilih Item Kebutuhan dari daftar.';
 if (!/^\d{1,16}(?:\.\d{1,2})?$/.test(amount) || !/[1-9]/.test(amount)) return 'Nominal harus positif dengan maksimal dua angka desimal.';
 if (attachment && (!['application/pdf','image/png','image/jpeg'].includes(attachment.type) || attachment.size > 2*1024*1024)) return 'Gunakan PDF, PNG, atau JPEG maksimal 2 MiB.';
 return '';
}

export function reviewPayload(row: CashRequest, status: ReviewStatus, note: string) {
 const { date, sequence, item, amount, projectId } = row;
 const picId = row.picId.trim(), description = row.description.trim();
 const error = validationError({item, amount});
 if (error) throw new Error(error);
 if (!picId || picId.length > 120 || !date || !Number.isInteger(sequence) || sequence < 1 || sequence > 2147483647 || description.length > 2000)
   throw new Error('Periksa PIC ID, tanggal, nomor pengajuan, dan keterangan.');
 return {picId, date, sequence, item, description, amount, projectId, status, decision_note:status === 'pending' ? '' : note.trim()};
}

export function reviewForm(fields: ReturnType<typeof reviewPayload>, attachment?:File) {
 const error = validationError({...fields, attachment});
 if (error) throw new Error(error);
 const body = new FormData();
 for (const [name, value] of Object.entries(fields)) {
   if (value != null) body.set(name, String(value));
 }
 if (attachment) body.set('attachment', attachment);
 return body;
}
