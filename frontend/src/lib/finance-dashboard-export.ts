import { balances, cents, kindLabels, monthly, monthLabel, type Entry } from './finance-dashboard.ts';
import type { FinanceProject } from './finance-projects.ts';

const mime = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';
const main = 'http://schemas.openxmlformats.org/spreadsheetml/2006/main';
const rel = 'http://schemas.openxmlformats.org/officeDocument/2006/relationships';
const pkg = 'http://schemas.openxmlformats.org/package/2006';
const escapeXml = (s: string) => s.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('\r', '&#13;');
// SpreadsheetML escape sequences also need escaping when they occur literally in user text.
const cellText = (s: string) => escapeXml(s.replace(/_x[0-9a-f]{4}_/gi, m => '_x005F_' + m.slice(1))
  .replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\ufffe\uffff]/g, c => `_x${c.charCodeAt(0).toString(16).padStart(4,'0')}_`));
type Value = string | number | bigint | null | undefined;
function decimal(c: bigint) {
  const a = c < 0n ? -c : c;
  return `${c < 0n ? '-' : ''}${a / 100n}.${String(a % 100n).padStart(2, '0')}`;
}
function worksheet(doc: Document, rows: Value[][]) {
  const table = doc.createElement('table');
  for (const values of rows) {
    const row = table.insertRow();
    for (const value of values) {
      const cell = row.insertCell();
      cell.dataset.type = typeof value === 'bigint' || typeof value === 'number' ? 'n' : 's';
      cell.textContent = typeof value === 'bigint' ? decimal(value) : String(value ?? '');
    }
  }
  const data = Array.from(table.rows, (row, i) => `<row r="${i + 1}">${Array.from(row.cells, cell =>
    cell.dataset.type === 'n' ? `<c><v>${cell.textContent}</v></c>` : `<c t="inlineStr"><is><t xml:space="preserve">${cellText(cell.textContent ?? '')}</t></is></c>`).join('')}</row>`).join('');
  return `<worksheet xmlns="${main}"><sheetData>${data}</sheetData></worksheet>`;
}

// ZIP store method: a local header and central-directory record for each OOXML part.
const utf8 = new TextEncoder();
const crcTable = Uint32Array.from({length: 256}, (_, n) => {
  for (let i = 0; i < 8; i++) n = (n >>> 1) ^ (n & 1 ? 0xedb88320 : 0);
  return n >>> 0;
});
function archive(parts: Record<string,string>) {
  const files: BlobPart[] = [], directory: BlobPart[] = [];
  let offset = 0, size = 0;
  for (const [path, xml] of Object.entries(parts)) {
    const name = utf8.encode(path), bytes = utf8.encode(xml);
    let crc = -1;
    for (const b of bytes) crc = (crc >>> 8) ^ crcTable[(crc ^ b) & 255];
    const local = new DataView(new ArrayBuffer(30)), central = new DataView(new ArrayBuffer(46));
    local.setUint32(0, 0x04034b50, true); central.setUint32(0, 0x02014b50, true); central.setUint16(4, 20, true);
    for (const [header, base] of [[local, 4], [central, 6]] as const) {
      header.setUint16(base, 20, true); header.setUint16(base+8, 33, true); // 1980-01-01
      header.setUint32(base+10, ~crc, true); header.setUint32(base+14, bytes.length, true);
      header.setUint32(base+18, bytes.length, true); header.setUint16(base+22, name.length, true);
    }
    central.setUint32(42, offset, true);
    files.push(local.buffer, name, bytes); directory.push(central.buffer, name);
    offset += 30 + name.length + bytes.length; size += 46 + name.length;
  }
  const end = new DataView(new ArrayBuffer(22)), count = Object.keys(parts).length;
  end.setUint32(0, 0x06054b50, true); end.setUint16(8,count,true); end.setUint16(10,count,true);
  end.setUint32(12,size,true); end.setUint32(16,offset,true);
  return new Blob([...files,...directory,end.buffer], {type:mime});
}

export function buildDashboardWorkbook(project: FinanceProject, entries: Entry[], month: string, doc: Document = document) {
  if (!monthLabel(month)) throw new Error('Bulan tidak valid.');
  const sheets = new Map<string,string>();
  const add = (title: string, rows: Value[][]) => sheets.set(title, worksheet(doc, [
    ['Nama Proyek',project.name], ['Kode Proyek',project.code], ['ID Proyek',project.id], ['Bulan',month], ...rows]));
  const ledger = balances(entries);
  const opening = ledger.filter(({entry}) => entry.date.slice(0,7) < month).at(-1)?.total ?? 0n;
  const movements = ledger.filter(({entry}) => entry.date.slice(0,7) === month);
  const closing = movements.at(-1)?.total ?? opening;
  const cols = ['ID Entri','Tanggal','Pengajuan Ke-','Jenis','ID PIC','Item','Keterangan','Nominal (Rp)','Ada Bukti Entri','Revisi',
    'ID Pengajuan Disetujui','Tanggal Pengajuan','ID PIC Pengajuan','Item Kebutuhan','Keterangan Pengajuan','Nominal Pengajuan (Rp)','Catatan Keputusan'];
  const details = (e: Entry): Value[] => {
    const a = e.approved_request;
    return [e.id,e.date,e.sequence,kindLabels[e.kind],e.picId,e.item,e.description,cents(e.amount),e.hasAttachment?'Ya':'Tidak',e.revision,
      a?.id,a?.date,a?.pic_id,a?.item,a?.description,a ? cents(a.amount) : null,a?.decision_note];
  };
  add('Saldo', [['Saldo Awal (Rp)',opening],['Saldo Akhir (Rp)',closing],[...cols,'Saldo Berjalan (Rp)'],...movements.map(({entry,total}) => [...details(entry),total])]);
  // Rekap uses the request date/amount, not the linked receipt date/amount. Keep the original beside it.
  const byId = new Map(entries.map(e => [e.id,e]));
  for (const [source,title] of [['rekap','Rekap Pengajuan KAS'],['keluar','Kas Keluar'],['masuk','Kas Masuk'],['akumulasi','Akumulasi KAS']] as const) {
    const group = monthly(entries,source).find(g => g.month === month);
    add(title,[['Total (Rp)',group?.total ?? 0n], ...(source === 'rekap' ? [
      ['Tanggal Rekap','Nominal Rekap (Rp)',...cols],...(group?.entries ?? []).map(e => [e.date,cents(e.amount),...details(byId.get(e.id)!)])
    ] : [cols,...(group?.entries ?? []).map(details)])]);
  }
  const names = [...sheets.keys()];
  const parts: Record<string,string> = {
    '[Content_Types].xml': `<Types xmlns="${pkg}/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>${names.map((_,i)=>`<Override PartName="/xl/worksheets/sheet${i+1}.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`).join('')}</Types>`,
    '_rels/.rels': `<Relationships xmlns="${pkg}/relationships"><Relationship Id="rId1" Type="${rel}/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
    'xl/workbook.xml': `<workbook xmlns="${main}" xmlns:r="${rel}"><sheets>${names.map((name,i)=>`<sheet name="${name}" sheetId="${i+1}" r:id="rId${i+1}"/>`).join('')}</sheets></workbook>`,
    'xl/_rels/workbook.xml.rels': `<Relationships xmlns="${pkg}/relationships">${names.map((_,i)=>`<Relationship Id="rId${i+1}" Type="${rel}/worksheet" Target="worksheets/sheet${i+1}.xml"/>`).join('')}</Relationships>`
  };
  names.forEach((name,i)=>parts[`xl/worksheets/sheet${i+1}.xml`] = sheets.get(name)!);
  return archive(parts);
}

export async function exportDashboardMonth(project: FinanceProject, entries: Entry[], month: string) {
  const url = URL.createObjectURL(buildDashboardWorkbook(project, entries, month));
  const link = document.createElement('a');
  try {
    link.href = url; link.download = `Dasbor-Proyek-${project.id}-${month}.xlsx`;
    document.body.append(link); link.click();
  } finally {
    link.remove(); setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
}
