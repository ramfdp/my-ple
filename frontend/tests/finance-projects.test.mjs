import assert from 'node:assert/strict';
import test from 'node:test';
import { filterProjects, imageError } from '../src/lib/finance-projects.ts';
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
