import assert from 'node:assert/strict';
import test from 'node:test';
import { filterProjects, imageError, projectLabel, projectPayload, validProjectCode } from '../src/lib/finance-projects.ts';
test('dashboard labels show optional code without exposing internal IDs', () => {
  for (const code of [undefined, null, '', '   ', '00504']) {
    assert.equal(projectLabel({id:42, name:'Bukit', code}), code?.trim() ? '00504 / Bukit' : 'Bukit');
  }
});
test('create and edit send code separately from the name, including an explicit clear', () => {
  assert.deepEqual(projectPayload(' Bukit ', '00504', 'photo'), {name:'Bukit', code:'00504', image:'photo'});
  assert.equal(JSON.stringify(projectPayload('Bukit', '')), JSON.stringify({name:'Bukit', code:''}));
});
test('project codes allow blank or ASCII digits without losing leading zeros', () => {
  for (const code of ['', '504', '0004']) assert.equal(validProjectCode(code), true);
  for (const code of [' 504', '50.4', '-5', 'PRJ504', '1e2']) assert.equal(validProjectCode(code), false);
  assert.equal(projectPayload('merapi', '0004').code, '0004');
  assert.equal(projectLabel({name:'merapi', code:'504'}), '504 / merapi');
});
const rows = [{id:1,name:'Bukit',image:'photo'}, {id:2,name:'Bukit Timur',image:''}];
test('filters combine trimmed case-insensitive names with image presence', () => {
  assert.deepEqual(filterProjects(rows,' BUKIT ','with'), [rows[0]]);
  assert.deepEqual(filterProjects(rows,'','without'), [rows[1]]);
  assert.deepEqual(filterProjects(rows,'timur','with'), []);
});
test('optional uploads allow only supported types up to 256 KiB inclusive', () => {
  assert.equal(imageError(undefined), '');
  for (const type of ['image/jpeg','image/png','image/webp']) assert.equal(imageError({type,size:262144}), '');
  assert.ok(imageError({type:'image/png',size:262145}));
  assert.ok(imageError({type:'image/svg+xml',size:1}));
});
