import assert from 'node:assert/strict';
import test from 'node:test';

import { LOOK_NAMES, LOOKS, lookFor } from './looks.js';
import { MODES, regionFor } from './looks/chladni.js';
import { project, stepStars } from './looks/hyperspace.js';
import { segmentsFor } from './looks/kaleidoscope.js';
import { seedAt } from './looks/julia.js';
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

test('the Chladni plate follows the loudest region and does not flicker', () => {
  const lowHeavy = Float32Array.from({ length: 64 }, (_, i) => (i < 8 ? 1 : 0.1));
  const highHeavy = Float32Array.from({ length: 64 }, (_, i) => (i >= 56 ? 1 : 0.1));
  const flat = new Float32Array(64).fill(0.5);

  assert.equal(regionFor(lowHeavy, 3), 0);
  assert.equal(regionFor(highHeavy, 0), MODES.length - 1);
  assert.equal(regionFor(flat, 4), 4, 'a steady, even spectrum keeps the current pattern');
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
  for (const [x, y] of figurePoints(loud, 10, 400, 300)) {
    assert.ok(x >= 0 && x <= 400 && y >= 0 && y <= 300);
  }
});
