import assert from 'node:assert/strict';
import test from 'node:test';

import { chooseLook, LOOK_NAMES, LOOKS, lookFor, songLook } from './looks.js';
import { advancePlate, MAX_HOLD, MIN_HOLD, MODES, plateState } from './looks/chladni.js';
import { newStar, project, stepStars, twinkle, warpLevel } from './looks/hyperspace.js';
import { segmentsFor } from './looks/kaleidoscope.js';
import { seedAt } from './looks/julia.js';
import { novaAt, relaxationFor } from './looks/newton.js';
import { beamAngles } from './looks/laser.js';
import { figurePoints } from './looks/scope.js';

test('every look has a renderer, and a song only ever lands on one of them', () => {
  for (const name of LOOK_NAMES) assert.equal(typeof LOOKS[name], 'function', name);

  const seen = new Set();
  for (let i = 0; i < 2000; i++) {
    const look = lookFor(`/chat/art/track-${i}`);
    assert.ok(LOOK_NAMES.includes(look), look);
    seen.add(look);
  }
  assert.equal(seen.size, LOOK_NAMES.length, 'songs should spread over every look');
  assert.equal(lookFor('same song'), lookFor('same song'));
});

test('the Chladni plate follows what just got louder, not what is always loudest', () => {
  const frame = 1 / 60;
  const bassy = Float32Array.from({ length: 64 }, (_, i) => (i < 8 ? 0.9 : 0.2));
  const hats = Float32Array.from({ length: 64 }, (_, i) => (i < 8 ? 0.9 : i >= 56 ? 0.6 : 0.2));
  const run = (state, spectrum, seconds, beatEvery = 0) => {
    for (let t = 0; t < seconds; t += frame) {
      const beat = beatEvery > 0 && Math.abs(t % beatEvery) < frame / 2;
      advancePlate(state, spectrum, frame, beat);
    }
    return state.region;
  };

  // A steady bass line becomes the usual: the bass region does not hog the plate.
  const plate = plateState();
  run(plate, bassy, MAX_HOLD - 1);
  // Hi-hats come in: the top region rose against its usual, though the bass is louder.
  assert.equal(run(plate, hats, 0.5 + MIN_HOLD), MODES.length - 1);
});

test('the Chladni plate never flickers and never stands still for long', () => {
  const frame = 1 / 60;
  const plate = plateState();
  const changes = [];
  let last = plate.region;
  const noisy = new Float32Array(64);

  for (let t = 0; t < 40; t += frame) {
    for (let i = 0; i < noisy.length; i++) noisy[i] = 0.3 + 0.3 * Math.sin(t * 3 + i * 0.7) * Math.sin(t * 1.3 - i);
    const region = advancePlate(plate, noisy, frame, false);
    if (region !== last) changes.push(t);
    last = region;
  }

  for (let i = 1; i < changes.length; i++) assert.ok(changes[i] - changes[i - 1] >= MIN_HOLD - frame);
  assert.ok(changes.length >= 40 / MAX_HOLD - 1, `${changes.length} changes in 40 s`);

  // Even a frozen spectrum moves on after MAX_HOLD.
  const still = plateState();
  const flat = new Float32Array(64).fill(0.5);
  for (let t = 0; t < MAX_HOLD + 0.5; t += frame) advancePlate(still, flat, frame, false);
  assert.notEqual(still.region, 0);
});

test('stars come closer and start over far away once they pass the screen', () => {
  const stars = [
    { x: 0.5, y: 0.5, z: 0.5, colour: 0 },
    { x: 0.5, y: 0.5, z: 0.03, colour: 0 },
  ];
  stepStars(stars, 0.1, () => 0.25);

  assert.ok(Math.abs(stars[0].z - 0.4) < 1e-9);
  assert.equal(stars[1].z, 1, 'a star that passed restarts at the far end');

  const [farX] = project({ x: 0.5, y: 0 }, 1, 400, 300);
  const [nearX] = project({ x: 0.5, y: 0 }, 0.25, 400, 300);
  assert.ok(nearX > farX && farX > 200, 'closer stars spread further from the middle');
});

test('a beat warps hyperspace at once, and the warp holds before it settles', () => {
  const frame = 1 / 60;
  let warp = warpLevel(0, 1, frame);
  assert.equal(warp, 1, 'full warp on the beat');

  // The beat's own pulse is gone after a few frames; the warp is not.
  let pulse = 1;
  let t = 0;
  for (; t < 0.3; t += frame) {
    pulse *= 0.88;
    warp = warpLevel(warp, pulse, frame);
  }
  assert.ok(warp > 0.55, `still warping after 0.3 s (${warp.toFixed(2)})`);

  for (; t < 3; t += frame) warp = warpLevel(warp, 0, frame);
  assert.ok(warp < 0.02, 'settled after a few seconds');
});

test('stars twinkle deeply, deeper with treble, each on its own rhythm', () => {
  const star = newStar(() => 0.5);
  const lows = (high) => {
    let low = 1;
    for (let clock = 0; clock < 2; clock += 0.01) low = Math.min(low, twinkle(star, clock, high).brightness);
    return low;
  };

  assert.ok(lows(0) < 0.7, 'visible even without treble');
  assert.ok(lows(1) < 0.15, 'nearly dark at the bottom with full treble');
  assert.ok(lows(1) < lows(0));

  const other = { ...star, phase: star.phase + Math.PI };
  assert.notEqual(twinkle(star, 0.3, 0.5).brightness, twinkle(other, 0.3, 0.5).brightness);
});

test('the kaleidoscope always has an even number of segments', () => {
  for (const mids of [-1, 0, 0.2, 0.5, 0.9, 1, 2]) {
    const segments = segmentsFor(mids);
    assert.ok(segments >= 6 && segments <= 12 && segments % 2 === 0, `${mids} -> ${segments}`);
  }
});

test('the Julia constant stays in the filigree family', () => {
  const [x, y] = seedAt(1, 0);
  assert.ok(Math.abs(Math.hypot(x, y) - 0.7885) < 1e-9);
  assert.ok(Math.hypot(...seedAt(1, 1)) > Math.hypot(x, y), 'the bass swells it');
});

test('the laser fan points up and opens on a beat', () => {
  const calm = beamAngles(12, 0, 0, 0);
  const beat = beamAngles(12, 0, 0, 1);

  assert.equal(calm.length, 12);
  for (const angle of calm) assert.ok(angle < 0 && angle > -Math.PI, 'every beam points up');
  assert.ok(beat[11] - beat[0] > calm[11] - calm[0]);
});

test('the scope draws silence as a dot in the middle and stays on screen', () => {
  const silence = new Float32Array(100);
  for (const [x, y] of figurePoints(silence, 10, 400, 300)) assert.deepEqual([x, y], [200, 150]);

  const loud = Float32Array.from({ length: 100 }, (_, i) => (i % 2 ? 1 : -1));
  for (const gain of [1, 3]) {
    for (const [x, y] of figurePoints(loud, 10, 400, 300, gain)) {
      assert.ok(x >= 0 && x <= 400 && y >= 0 && y <= 300);
    }
  }

  // A wide wall: the figure spans the width, not just a square in the middle.
  const xs = figurePoints(loud, 10, 1920, 1080).map(([x]) => x);
  assert.ok(Math.max(...xs) - Math.min(...xs) > 1080, 'wider than the screen is tall');
});

test('the screen shows testing first, then the admin pick for this song, then the song', () => {
  const track = { trackId: 't1', artPath: '/chat/art/t1' };
  const own = songLook(track);
  const other = LOOK_NAMES.find((name) => name !== own);

  assert.equal(chooseLook({ track }), own);
  assert.equal(chooseLook({ track, override: { name: other, trackId: 't1' } }), other);
  // A pick for the song before, or a look this build does not have.
  assert.equal(chooseLook({ track, override: { name: other, trackId: 't0' } }), own);
  assert.equal(chooseLook({ track, override: { name: 'retired', trackId: 't1' } }), own);
  // Testing on a beamer beats an admin.
  assert.equal(chooseLook({ track, pinned: 'julia', override: { name: other, trackId: 't1' } }), 'julia');
  assert.equal(chooseLook({ track, cycling: true, cycleIndex: 2 }), LOOK_NAMES[2]);
  assert.equal(chooseLook({}), lookFor(''));
});

test('the Newton fractal steps further with the bass and drifts only with the mids', () => {
  assert.equal(relaxationFor(0), 1, 'no bass is plain Newton');
  assert.ok(relaxationFor(1) > relaxationFor(0.5) && relaxationFor(0.5) > 1);
  assert.equal(relaxationFor(5), relaxationFor(1), 'the bass is capped');

  assert.deepEqual(novaAt(1, 0).map(Math.abs), [0, 0], 'no mids, no drift');
  assert.ok(Math.hypot(...novaAt(1, 1)) > Math.hypot(...novaAt(1, 0.3)));
});
