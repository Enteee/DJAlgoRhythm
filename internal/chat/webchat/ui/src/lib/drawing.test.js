import assert from 'node:assert/strict';
import test from 'node:test';

import {
  decode,
  encode,
  farEnough,
  MAX_POINTS,
  simplify,
  snap,
  toPath,
  validate,
} from './drawing.js';

test('a straight line drawn with many points keeps only its ends', () => {
  const line = [];
  for (let x = 0; x <= 100; x++) line.push(x, 50);
  assert.deepEqual(simplify(line), [0, 50, 100, 50]);
});

test('a corner survives simplification', () => {
  const corner = [0, 0, 25, 0, 50, 0, 50, 25, 50, 50];
  assert.deepEqual(simplify(corner), [0, 0, 50, 0, 50, 50]);
});

test('points too close to the last one are dropped while drawing', () => {
  assert.ok(farEnough([], 3, 3));
  assert.ok(!farEnough([10, 10], 11, 10));
  assert.ok(farEnough([10, 10], 12, 10));
});

test('points snap onto the grid', () => {
  assert.equal(snap(-4), 0);
  assert.equal(snap(300), 255);
  assert.equal(snap(12.6), 13);
});

test('a drawing round-trips and nothing else gets through', () => {
  const strokes = [{ c: 0, w: 1, p: [1, 2, 3, 4] }];
  const doc = encode(strokes);
  assert.ok(validate(doc));
  assert.deepEqual(decode(JSON.parse(JSON.stringify(doc))), strokes);

  assert.equal(encode([]), null);
  assert.deepEqual(decode(null), []);
  assert.ok(!validate({ v: 2, s: [] }));
  assert.ok(!validate({ v: 1, s: [{ c: 8, w: 0, p: [1, 1] }] }));
  assert.ok(!validate({ v: 1, s: [{ c: 0, w: 0, p: [1, 256] }] }));
  assert.ok(!validate({ v: 1, s: [{ c: 0, w: 0, p: [1] }] }));
  const huge = Array.from({ length: 2 * (MAX_POINTS + 1) }, () => 5);
  assert.ok(!validate({ v: 1, s: [{ c: 0, w: 0, p: huge }] }));
});

test('paths: a dot for a tap, a line for two points, curves beyond', () => {
  assert.equal(toPath([5, 5]), 'M5 5h0.01');
  assert.equal(toPath([0, 0, 10, 10]), 'M0 0L10 10');
  assert.match(toPath([0, 0, 10, 0, 10, 10]), /^M0 0Q10 0 10 5L10 10$/);
});
