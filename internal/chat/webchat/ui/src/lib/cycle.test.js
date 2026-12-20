import assert from 'node:assert/strict';
import test from 'node:test';

import { capacityFrom, fillShown, oneAt, swapSome } from './cycle.js';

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

test('a capped list keeps who is on screen and fills from the ranking', () => {
  const ranked = ['a', 'b', 'c', 'd', 'e'];
  assert.deepEqual(fillShown([], ranked, 3), ['a', 'b', 'c']);
  // Whoever was on screen stays; someone gone makes room for the next in line.
  assert.deepEqual(fillShown(['d', 'b', 'x'], ranked, 3), ['d', 'b', 'a']);
  assert.deepEqual(fillShown(['a'], ['a', 'b'], 5), ['a', 'b']);
});

test('a turn swaps some on screen for some who were not', () => {
  const ranked = ['a', 'b', 'c', 'd', 'e', 'f'];
  // A random that always picks the first: a out, the first unseen (d) in.
  const next = swapSome(['a', 'b', 'c'], ranked, 1, () => 0);
  assert.deepEqual(next, ['d', 'b', 'c']);
  const two = swapSome(['a', 'b', 'c'], ranked, 2, () => 0.99);
  assert.equal(new Set(two).size, 3);
  assert.equal(two.filter((id) => ['a', 'b', 'c'].includes(id)).length, 1);
  // Nobody waiting: nothing changes.
  assert.deepEqual(swapSome(['a', 'b'], ['a', 'b'], 2), ['a', 'b']);
});

test('over enough turns everyone gets on screen', () => {
  const ranked = Array.from({ length: 30 }, (_, i) => `u${i}`);
  let shown = fillShown([], ranked, 12);
  const seen = new Set(shown);
  let seed = 7;
  const random = () => ((seed = (seed * 16807) % 2147483647) / 2147483647);
  for (let turn = 0; turn < 200; turn++) {
    shown = swapSome(shown, ranked, 3, random);
    shown.forEach((id) => seen.add(id));
    assert.equal(new Set(shown).size, 12);
  }
  assert.equal(seen.size, 30);
});

test('as many chips as the height holds, leaving room for +N', () => {
  // Three rows of 30px: chips 1-4 on the first, 5-7 on the second, 8-9 on the third.
  const bottoms = [30, 30, 30, 30, 65, 65, 65, 100, 100];
  assert.equal(capacityFrom(bottoms, 200), 9); // everyone fits
  assert.equal(capacityFrom(bottoms, 70), 6); // two rows: 7 fit, one makes way for +N
  assert.equal(capacityFrom(bottoms, 32), 3);
  assert.equal(capacityFrom(bottoms, 10), 1); // never nobody
  assert.equal(capacityFrom([], 100), 0);
});
