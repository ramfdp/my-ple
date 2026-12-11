import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import * as cash from '../src/lib/cash-requests.ts';
const row={id:12,picId:'PIC-Z',date:'2026-02-07',sequence:4,month:'February',item:'ATK',description:'Kertas A4',amount:'9999999999999999.99',hasAttachment:true};
test('display preserves the AppSheet amount format without IEEE-754 rounding',()=>{
  assert.equal(cash.formatInboxAmount(row.amount),'Rp9,999,999,999,999,999.99');
  assert.equal(cash.formatInboxAmount('0.05'),'Rp0.05');
});
test('search and filter use available fields and attachment state',()=>{
  assert.ok(cash.matchesCashRequest(row,' kertas ',{date:'2026-02-07',attachment:'yes',amount:'9999999999999999.99'}));
  assert.ok(!cash.matchesCashRequest(row,'kertas',{attachment:'no'}));
  assert.ok(!cash.matchesCashRequest(row,'nonexistent',{}));
  assert.ok(!cash.matchesCashRequest(row,'',{amount:'9999999999999999.98'}));
  assert.ok(cash.matchesCashRequest(row,'',{amount:'Rp9,999,999,999,999,999.99'}));
  assert.ok(cash.matchesCashRequest({...row,amount:'1234.50'},'',{amount:'1,234.5'}));
  assert.ok(!cash.matchesCashRequest({...row,amount:'1234.50'},'',{amount:'12,34.50'}));
  assert.ok(cash.matchesCashRequest(row,'',{sequence:'4',month:'February',item:'ATK',picId:'pic-z'}));
});
test('the internal inbox uses the six observed columns in a semantic table',()=>{
 const page=readFileSync(new URL('../src/routes/finance-app/pengajuan-kas/ProjectRequests.svelte',import.meta.url),'utf8');
 assert.match(page,/<table\b/);
 assert.deepEqual(cash.inboxColumns.map(x=>x.label),['Nama Project','Bulan','Pengajuan Ke-','Item Kebutuhan','Nominal','Keterangan']);
 assert.doesNotMatch(page,/<details>/);
});
