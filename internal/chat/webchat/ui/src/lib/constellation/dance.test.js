import { test } from 'node:test';
import assert from 'node:assert/strict';

import { createGroove, danceAmount, DEFAULT_BEAT_MS, foldGap, MOVES, HEADINGS, poseOf, STILL, stepGroove, turnOf } from './dance.js';

const quiet = { kick: 0, bass: 0, high: 0, now: 0 };

test('a gap between kicks folds into dance tempo, and a pause is no tempo', () => {
  assert.equal(foldGap(500), 500);
  assert.equal(foldGap(1000), 500);
  assert.equal(foldGap(250), 500);
  assert.equal(foldGap(5000), null);
  assert.equal(foldGap(0), null);
});

test('the groove takes the tempo of steady kicks and lands its beats on them', () => {
  const groove = createGroove();
  const kickEvery = 400;
  const frame = 16;
  let next = 0;
  for (let now = 0; now < 8000; now += frame) {
    const hit = now >= next;
    if (hit) next += kickEvery;
    stepGroove(groove, now, frame, hit);
  }
  assert.ok(Math.abs(groove.beatMs - kickEvery) < 25, `beat ${groove.beatMs}`);
});

test('without kicks the groove runs at the default beat', () => {
  const groove = createGroove();
  for (let i = 0; i < 100; i++) stepGroove(groove, i * 10, 10, false);
  assert.equal(groove.beatMs, DEFAULT_BEAT_MS);
  assert.ok(Math.abs(groove.beats - 1000 / DEFAULT_BEAT_MS) < 1e-9);
});

test('nobody dances at amount 0', () => {
  assert.equal(poseOf(7, 0.5, { kick: 1, bass: 1, high: 1, now: 0 }, 0), STILL);
});

test('every move moves someone between beats', () => {
  for (let seed = 0; seed < MOVES.length; seed++) {
    const pose = poseOf(seed, 0.5, quiet, 1);
    const moved = Math.abs(pose.dx) + Math.abs(pose.dy) + Math.abs(pose.tilt);
    assert.ok(moved > 0.5, `${MOVES[seed]} stood still`);
  }
});

test('a kick squashes, louder music moves more', () => {
  const kicked = poseOf(0, 0, { kick: 1, bass: 0, high: 0, now: 0 }, 1);
  assert.ok(kicked.sx > 1 && kicked.sy < 1);
  const soft = poseOf(0, 0.5, quiet, 1);
  const loud = poseOf(0, 0.5, { kick: 0, bass: 1, high: 0, now: 0 }, 1);
  assert.ok(Math.abs(loud.dy) > Math.abs(soft.dy));
});

test('someone keeps turning, the more they dance the further', () => {
  const travelled = (amount) => {
    let total = 0;
    let last = turnOf(12345, 0, amount, 4);
    for (let t = 0.05; t < 128; t += 0.05) {
      const now = turnOf(12345, t, amount, 4);
      total += Math.abs(now - last);
      last = now;
    }
    return total;
  };
  assert.ok(travelled(0.5) > 10 * Math.PI, `calm: ${travelled(0.5)}`);
  assert.ok(travelled(1.6) > travelled(0.5));
  assert.equal(turnOf(12345, 3, 0, 4), 0);
});

test('between turns the heading is one of the headings, held', () => {
  for (let seed = 1; seed < 50; seed++) {
    const settled = turnOf(seed, 40 + (seed % 4) + 3.5, 0.5, 4);
    const step = (settled / (2 * Math.PI)) * HEADINGS;
    assert.ok(Math.abs(step - Math.round(step)) < 1e-9 && settled >= 0 && settled < 2 * Math.PI, `seed ${seed}: ${settled}`);
  }
});

test('the name turns on its own, not with the body', () => {
  let apart = 0;
  for (let t = 0; t < 128; t += 0.25) {
    const pose = poseOf(777, t, quiet, 1);
    if (Math.abs(pose.nameTurn - turnOf(777, t - (((777 >> 3) % 8) / 8) * 0.12, 1, 4)) > 0.1) apart++;
  }
  assert.ok(apart > 0);
});

test('the calmer the mood, the less everyone dances', () => {
  const dinner = danceAmount(0.1);
  const christmas = danceAmount(0.3);
  const party = danceAmount(0.7);
  const full = danceAmount(1);
  assert.ok(dinner < 0.15 && dinner < christmas && christmas < party && party < full);
  assert.ok(full > 1.2);
});
