import assert from 'node:assert/strict';
import test from 'node:test';

import { markColor } from './mark.js';

test('a colour depends on the user ID alone, so a new name keeps it', () => {
  assert.equal(markColor('u_1a2b3c'), markColor('u_1a2b3c'));
});

test('different people mostly get different colours', () => {
  const ids = Array.from({ length: 40 }, (_, i) => `u_${(i * 7919).toString(16)}`);
  const colours = new Set(ids.map((id) => markColor(id)));
  assert.ok(colours.size >= 36, `only ${colours.size} distinct colours for 40 people`);
});

test('IDs one character apart do not get neighbouring hues', () => {
  const hueOf = (id) => Number(/hsl\((\d+)/.exec(markColor(id))[1]);
  let close = 0;
  for (let i = 0; i < 20; i++) {
    const apart = Math.abs(hueOf(`guest-${i}`) - hueOf(`guest-${i + 1}`));
    if (Math.min(apart, 360 - apart) < 10) close++;
  }
  assert.ok(close <= 2, `${close} of 20 neighbours share a hue`);
});
