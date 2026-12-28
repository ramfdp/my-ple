import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFileSync } from 'node:fs';
import { compile } from 'svelte/compiler';

import * as access from '../src/lib/finance-guest-access.ts';

test('invitation sends email and the exact PIC string; invalid codes are rejected', () => {
  assert.deepEqual(access.invitation('a@example.org', '0042'), { email: 'a@example.org', pic_code: '0042' });
  for (const code of ['', '4 2', '4e2', '-12']) assert.throws(() => access.invitation('a@example.org', code));
});

test('guest labels use the backend name, with a distinguishable legacy fallback', () => {
  const email = 'legacy@example.org';
  assert.equal(access.guestLabel({ email, guest_name: '44312_504/merapi_1' }), '44312_504/merapi_1');
  assert.equal(access.guestLabel({ email }), email);
  assert.equal(access.guestLabel({ email, guest_name: '  ' }), email);
});

const source = readFileSync(new URL('../src/routes/finance-app/dashboard-project/GuestAccess.svelte', import.meta.url), 'utf8');
test('invite form requires a digits-only text PIC, preserving leading zeroes', () => {
  const { js } = compile(source, { generate: 'server' });
  const input = js.code.match(/Kode PIC\s*<input[^>]+>/)?.[0] ?? '';
  for (const attribute of ['type="text"', 'inputmode="numeric"', 'pattern="[0-9]+"', 'required']) assert.ok(input.includes(attribute), attribute);
});

test('guest list displays registered email beside guest name without duplicating fallback', () => {
  const { js } = compile(source, { generate: 'server' });
  assert.match(js.code, /class="email[^"]*"[\s\S]*guest\.email/);
  assert.match(js.code, /guestLabel\(guest\)\s*!==\s*guest\.email/);
});
