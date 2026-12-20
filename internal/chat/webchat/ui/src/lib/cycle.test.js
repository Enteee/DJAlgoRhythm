import assert from 'node:assert/strict';
import test from 'node:test';

import { oneAt } from './cycle.js';

test('one item at a time, in turn, from a per-person start', () => {
  const list = ['a', 'b', 'c'];
  assert.deepEqual(
    [0, 1, 2, 3].map((step) => oneAt(list, step, 0)),
    ['a', 'b', 'c', 'a'],
  );
  assert.equal(oneAt(list, 0, 1), 'b');
  assert.equal(oneAt(['only'], 7, 3), 'only');
  assert.equal(oneAt([], 1, 0), undefined);
  assert.equal(oneAt(undefined, 1, 0), undefined);
});
