import { test } from 'node:test';
import assert from 'node:assert/strict';

import { clock, guessing, places, revealed, secondsUntil } from './quiz.js';

test('the phases read from the quiz state', () => {
  assert.equal(guessing({ on: true, phase: 'guessing' }), true);
  assert.equal(guessing({ on: false, phase: 'guessing' }), false);
  assert.equal(guessing(null), false);
  assert.equal(revealed({ on: true, phase: 'revealed' }), true);
  assert.equal(revealed({ on: true, phase: 'guessing' }), false);
});

test('the countdown', () => {
  assert.equal(secondsUntil(10_500, 1_000), 10);
  assert.equal(secondsUntil(1_000, 5_000), 0);
  assert.equal(secondsUntil(0, 5_000), 0);
  assert.equal(clock(90), '1:30');
  assert.equal(clock(5), '0:05');
});

test('ties share a place, and only the first n are listed', () => {
  const scores = [
    { name: 'Noah', points: 5 },
    { name: 'Lena', points: 3 },
    { name: 'Mia', points: 3 },
    { name: 'Sam', points: 1 },
  ];
  assert.deepEqual(
    places(scores, 3).map((s) => [s.name, s.place]),
    [
      ['Noah', 1],
      ['Lena', 2],
      ['Mia', 2],
    ],
  );
  assert.deepEqual(places(undefined), []);
});
