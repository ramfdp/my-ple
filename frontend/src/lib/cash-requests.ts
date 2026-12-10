export const PUBLIC_CASH_FORM = '/form/pengajuan-kas';
export const items = ["ATK", "APD", "BBM", "DAPUR", "AIR, LISTRIK, INTERNET, TELEPON", "U. PIKET", "KONSUMSI RAPAT", "KEB. RT", "PERBAIKAN & PEMELIHARAAN KENDARAAN", "KEBERSIHAN", "LEMBUR", "LAIN-LAIN"];
export interface CashRequest {
 id:number; picId:string; date:string; sequence:number; item:string; description:string;
 amount:string; month:string; hasAttachment:boolean;
}
export function monthFor(date:string) {
 const month = Number(date.slice(5,7));
 return month >= 1 && month <= 12 ? new Intl.DateTimeFormat('en', {month:'long',timeZone:'UTC'}).format(Date.UTC(2000, month-1, 1)) : '';
}
export function validationError({ item, amount, attachment }: {item:string;amount:string;attachment?:Pick<File,'type'|'size'>}) {
 if (!items.includes(item)) return 'Pilih Item Kebutuhan dari daftar.';
 if (!/^\d{1,16}(?:\.\d{1,2})?$/.test(amount) || !/[1-9]/.test(amount)) return 'Nominal harus positif dengan maksimal dua angka desimal.';
 if (attachment && (!['application/pdf','image/png','image/jpeg'].includes(attachment.type) || attachment.size > 2*1024*1024)) return 'Gunakan PDF, PNG, atau JPEG maksimal 2 MiB.';
 return '';
}
