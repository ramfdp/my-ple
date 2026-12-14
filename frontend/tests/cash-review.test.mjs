import assert from 'node:assert/strict';
import test from 'node:test';
import * as cash from '../src/lib/cash-requests.ts';

const draft = { picId:'PIC-7', date:'2026-02-04', sequence:3, item:'ATK', description:'Kertas A4', amount:'9999999999999999.99', projectId:7 };
for (const status of ['pending','approved','rejected']) test('review payload ' + status, () => {
  assert.deepEqual(cash.reviewPayload({...draft, id:42, month:'February', hasAttachment:true}, status, '  cek  '),
    {...draft, status, decision_note:status === 'pending' ? '' : 'cek'});
});
test('invalid edits cannot be submitted', () => {
  for (const field of [{amount:'0'}, {sequence:0}, {picId:' '}, {item:'invalid'}])
    assert.throws(() => cash.reviewPayload({...draft,...field}, 'approved', ''));
});
test('multipart review preserves project scope, replaces attachment only on request', () => {
 const file = new File(['x'], 'x.pdf', {type:'application/pdf'});
 const fields = cash.reviewPayload(draft, 'approved', 'OK');
 const body = cash.reviewForm(fields, file);
 assert.equal(body.get('attachment').name, 'x.pdf');
 assert.equal(body.get('decision_note'), 'OK');
 assert.equal(body.get('projectId'), '7');
 assert.equal(cash.reviewForm({...fields, projectId:undefined}).has('projectId'), false);
 assert.equal(cash.reviewForm(fields).has('attachment'), false);
});
