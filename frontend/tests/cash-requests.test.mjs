import test from 'node:test';
import assert from 'node:assert/strict';
import { monthFor, validationError } from '../src/lib/cash-requests.ts';
test('English month follows selected date', () => {
 assert.equal(monthFor('2026-01-15'), 'January'); assert.equal(monthFor(''), '');
});
test('item, rupiah precision and attachment bounds', () => {
 const valid = {item:'ATK', amount:'0.01'};
 assert.equal(validationError(valid), '');
 for(const amount of ['0','-2','0.001','1e3']) assert.ok(validationError({...valid, amount}));
 assert.ok(validationError({...valid,item:'OTHER'}));
 for(const [type,size,allowed] of [['image/jpeg',2097152,true],['application/pdf',2097153,false],['text/html',12,false]])
   assert.equal(!validationError({...valid, attachment:{type,size}}),allowed);
});
