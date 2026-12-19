import assert from 'node:assert/strict';
import test from 'node:test';

import { markBackground, markOf } from './mark.js';

test('a mark depends on the user ID alone, so a new name keeps it', () => {
  assert.deepEqual(markOf('u_1a2b3c'), markOf('u_1a2b3c'));
  assert.equal(markBackground('u_1a2b3c'), markBackground('u_1a2b3c'));
});

test('a mark has two different colours', () => {
  for (const id of ['u_a', 'u_b', 'u_c', 'u_0123456789abcdef']) {
    const { from, to } = markOf(id);
    assert.notEqual(from, to, `${id} got a one-colour mark`);
  }
});

test('different people mostly get different marks', () => {
  const ids = Array.from({ length: 40 }, (_, i) => `u_${(i * 7919).toString(16)}`);
  const marks = new Set(ids.map((id) => markBackground(id)));
  assert.ok(marks.size >= 38, `only ${marks.size} distinct marks for 40 people`);
});

test('the phone and the wall agree on the colours', () => {
  const { from, to, angle } = markOf('u_42');
  assert.equal(markBackground('u_42'), `linear-gradient(${angle}deg, ${from}, ${to})`);
});
