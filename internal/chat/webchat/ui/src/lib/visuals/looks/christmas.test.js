import assert from 'node:assert/strict';
import test from 'node:test';

import { NUDGE_COOLDOWN, pendulums } from './ornaments.js';
import { swag } from './fairylights.js';

test('the ornaments come to rest in a steady bass and swing on a rise', () => {
  const frame = 1 / 60;
  const swing = (p) => Math.max(...p.angles.map(Math.abs));

  const steady = pendulums();
  for (let i = 0; i < 60 * 20; i++) steady.step({ dt: frame, bass: 0.4 });
  assert.ok(swing(steady) < 0.02, `still swinging ${swing(steady)} after 20 s of steady bass`);

  let nudges = 0;
  for (let i = 0; i < 60 * 4; i++) nudges += steady.step({ dt: frame, bass: i % 60 < 5 ? 0.8 : 0.3 }) ? 1 : 0;
  assert.ok(nudges >= 3, `only ${nudges} nudges for 4 rises`);
  assert.ok(swing(steady) > 0.05, 'the rises set them swinging');

  const busy = pendulums();
  let fired = 0;
  for (let i = 0; i < 60; i++) fired += busy.step({ dt: frame, bass: i % 2 ? 1 : 0 }) ? 1 : 0;
  assert.ok(fired <= Math.ceil(1 / NUDGE_COOLDOWN) + 1, `${fired} nudges in a second`);
});

test('a string of fairy lights hangs lowest in the middle', () => {
  const string = { top: 0.05, sag: 0.2 };
  assert.equal(swag(string, 0), 0.05);
  assert.equal(swag(string, 1), 0.05);
  assert.ok(Math.abs(swag(string, 0.5) - 0.25) < 1e-9);
  assert.ok(swag(string, 0.3) < swag(string, 0.5));
});
