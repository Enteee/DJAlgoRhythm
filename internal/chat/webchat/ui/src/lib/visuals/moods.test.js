import assert from 'node:assert/strict';
import test from 'node:test';

import { MOODS } from '../mood.js';
import { chooseLook, LOOK_MOODS, LOOK_NAMES, LOOKS, looksFor, songLook } from './looks.js';
import { BEAT_FLOOR, drive, easeEnergy, swayed } from './energy.js';
import { bokehRenderer } from './looks/bokeh.js';
import { nightskyRenderer } from './looks/nightsky.js';
import { silkRenderer } from './looks/silk.js';
import { HIT_COOLDOWN, LIFE, shockwaves } from './looks/shockwave.js';
import { fairylightsRenderer } from './looks/fairylights.js';
import { ornamentsRenderer } from './looks/ornaments.js';
import { snowfallRenderer } from './looks/snowfall.js';
import { treeRenderer } from './looks/tree.js';

test('every mood has at least ten looks, and every look serves a mood', () => {
  for (const mood of MOODS) assert.ok(looksFor(mood.code).length >= 10, `${mood.code}: ${looksFor(mood.code)}`);

  const codes = new Set(MOODS.map((mood) => mood.code));
  for (const name of LOOK_NAMES) {
    assert.ok(LOOK_MOODS[name]?.length, `${name} serves no mood`);
    for (const mood of LOOK_MOODS[name]) assert.ok(codes.has(mood), `${name}: unknown mood ${mood}`);
  }
  assert.deepEqual(Object.keys(LOOK_MOODS).sort(), [...LOOK_NAMES].sort());
});

test("a song's look stays inside the room's mood, and stays put", () => {
  for (const mood of MOODS) {
    const looks = looksFor(mood.code);
    const seen = new Set();
    for (let i = 0; i < 500; i++) {
      const look = songLook({ artPath: `/chat/art/track-${i}` }, mood.code);
      assert.ok(looks.includes(look), `${mood.code} got ${look}`);
      seen.add(look);
    }
    assert.equal(seen.size, looks.length, `${mood.code}: songs should spread over all its looks`);
  }

  const track = { artPath: '/chat/art/x' };
  assert.equal(songLook(track, 'dinner'), songLook(track, 'dinner'));
  assert.deepEqual(looksFor('rave'), LOOK_NAMES, 'an unknown mood offers every look');
});

test("an admin's pick and a pinned look still beat the mood", () => {
  const track = { trackId: 't1', artPath: '/chat/art/t1' };
  const outside = LOOK_NAMES.find((name) => !looksFor('dinner').includes(name));

  assert.ok(looksFor('dinner').includes(chooseLook({ track, mood: 'dinner' })));
  assert.equal(chooseLook({ track, mood: 'dinner', override: { name: outside, trackId: 't1' } }), outside);
  assert.equal(chooseLook({ track, mood: 'dinner', pinned: outside }), outside);
});

test('more energy is faster, punchier and brighter', () => {
  let previous = drive(0);
  for (let e = 0.1; e <= 1.0001; e += 0.1) {
    const next = drive(e);
    for (const knob of ['pace', 'punch', 'sway', 'glow']) assert.ok(next[knob] > previous[knob], `${knob} at ${e}`);
    previous = next;
  }
  assert.deepEqual(drive(2), drive(1), 'energy is capped');
});

test('a calm mood lets no beat through, a lively one does', () => {
  const loud = { bass: 1, mid: 1, high: 1, beat: true };
  const dinner = MOODS.find((mood) => mood.code === 'dinner').energy;
  const party = MOODS.find((mood) => mood.code === 'party').energy;

  assert.ok(drive(dinner).punch < BEAT_FLOOR);
  assert.equal(swayed(loud, dinner).beat, false);
  assert.ok(swayed(loud, dinner).bass < swayed(loud, party).bass);
  assert.equal(swayed(loud, party).beat, true);
});

test('Christmas is calm: no beat gets through, and the snow and lights still move', () => {
  const christmas = MOODS.find((mood) => mood.code === 'christmas');
  assert.ok(christmas, 'there is a Christmas mood');
  assert.ok(drive(christmas.energy).punch < BEAT_FLOOR);
  assert.equal(swayed({ bass: 1, mid: 1, high: 1, beat: true }, christmas.energy).beat, false);

  const own = ['snowfall', 'fairylights', 'tree', 'ornaments', 'snowflakes', 'frost', 'candles'];
  for (const name of own) assert.deepEqual(LOOK_MOODS[name], ['christmas'], name);
  for (const name of ['bokeh', 'nightsky', 'aurora', 'silk', 'ripples']) assert.ok(LOOK_MOODS[name].includes('christmas'), name);
  assert.deepEqual(looksFor('christmas').sort(), [...own, 'bokeh', 'nightsky', 'aurora', 'silk', 'ripples'].sort());
});

test('a new mood eases in rather than jumping', () => {
  let energy = 0.1;
  energy = easeEnergy(energy, 1, 1 / 60);
  assert.ok(energy > 0.1 && energy < 0.2, `one frame moved it to ${energy}`);
  for (let i = 0; i < 60 * 6; i++) energy = easeEnergy(energy, 1, 1 / 60);
  assert.ok(energy > 0.99, `six seconds got it to ${energy}`);
});

/** A 2D context that accepts every call, for drawing a frame without a browser. */
function fakeCanvas() {
  const gradient = { addColorStop() {} };
  const context = new Proxy(
    {},
    {
      get: (target, key) => {
        if (key in target) return target[key];
        if (key === 'createRadialGradient' || key === 'createLinearGradient') return () => gradient;
        return () => {};
      },
      set: (target, key, value) => {
        target[key] = value;
        return true;
      },
    },
  );
  return { width: 320, height: 180, getContext: (kind) => (kind === '2d' ? context : null) };
}

test('the new canvas looks draw frames in every mood', () => {
  const palette = [
    [200, 80, 60],
    [60, 120, 200],
    [240, 200, 90],
    [120, 60, 160],
  ];
  const canvasLooks = [
    bokehRenderer,
    silkRenderer,
    nightskyRenderer,
    snowfallRenderer,
    fairylightsRenderer,
    treeRenderer,
    ornamentsRenderer,
    LOOKS.snowfall,
  ];
  for (const make of canvasLooks) {
    const renderer = make(fakeCanvas());
    for (const mood of MOODS) {
      const { pace } = drive(mood.energy);
      for (let i = 0; i < 30; i++) {
        renderer.draw({
          palette,
          time: i / 30,
          dt: pace / 30,
          ...swayed({ bass: 0.6, mid: 0.4, high: 0.3, beat: i % 10 === 0 }, mood.energy),
          pulse: 0.5,
          spectrum: new Float32Array(64).fill(0.4),
          waveform: null,
          cover: null,
          energy: mood.energy,
        });
      }
    }
    renderer.destroy();
  }
});

test('the shader looks step aside where there is no WebGL', () => {
  const canvas = { width: 1, height: 1, getContext: () => null };
  for (const name of ['aurora', 'lava', 'ripples', 'ink', 'shockwave', 'discofloor', 'snowflakes', 'frost', 'candles']) {
    assert.equal(LOOKS[name](canvas), null, name);
  }
});

test('the shockwaves answer a modest rise in the bass, not a steady one', () => {
  const frame = 1 / 60;
  const started = (waves) => waves.ages.filter((age) => age < LIFE).length;

  // A steady bass: once the average has caught up, no more rings.
  const steady = shockwaves();
  for (let i = 0; i < 120; i++) steady.step({ dt: frame, bass: 0.5, beat: false });
  const settled = started(steady);
  for (let i = 0; i < 120; i++) steady.step({ dt: frame, bass: 0.5, beat: false });
  assert.equal(started(steady), 0, `a steady bass kept starting rings (${settled} at first)`);

  // A pulsing bass, well short of a beat, sets one off on every rise.
  const pulsing = shockwaves();
  let rings = 0;
  for (let i = 0; i < 240; i++) {
    const before = pulsing.ages.filter((age) => age === 0).length;
    pulsing.step({ dt: frame, bass: i % 30 < 4 ? 0.45 : 0.25, beat: false });
    rings += pulsing.ages.filter((age) => age === 0).length > before ? 1 : 0;
  }
  assert.ok(rings >= 6, `only ${rings} rings for 8 bass hits`);

  // However busy, never more often than the cooldown allows.
  const busy = shockwaves();
  let fired = 0;
  for (let i = 0; i < 60; i++) {
    const before = busy.ages.filter((age) => age === 0).length;
    busy.step({ dt: frame, bass: 1, beat: true });
    fired += busy.ages.filter((age) => age === 0).length > before ? 1 : 0;
  }
  assert.ok(fired <= Math.ceil(1 / HIT_COOLDOWN) + 1, `${fired} rings in a second`);
});
