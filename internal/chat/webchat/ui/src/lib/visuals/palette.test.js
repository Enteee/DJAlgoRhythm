import assert from 'node:assert/strict';
import test from 'node:test';

import { FALLBACK_PALETTE, PALETTE_SIZE, loadCover, paletteFrom } from './palette.js';

/** RGBA pixels: each [r, g, b, count] becomes count opaque pixels. */
function pixels(...runs) {
  const out = [];

  for (const [r, g, b, count] of runs) {
    for (let i = 0; i < count; i++) out.push(r, g, b, 255);
  }

  return out;
}

test('a vivid cover gives its own distinct colours, strongest first', () => {
  const palette = paletteFrom(
    pixels([220, 30, 40, 400], [30, 60, 200, 300], [250, 200, 20, 200], [20, 160, 70, 100]),
  );

  assert.equal(palette.length, PALETTE_SIZE);
  assert.deepEqual(palette[0], [220, 30, 40]);
  assert.equal(new Set(palette.map(String)).size, PALETTE_SIZE);
});

test('black and white carry no colour and fall back', () => {
  assert.deepEqual(paletteFrom(pixels([0, 0, 0, 500], [255, 255, 255, 500])), FALLBACK_PALETTE);
});

test('near-identical shades count once and are topped up', () => {
  const palette = paletteFrom(pixels([200, 40, 40, 300], [205, 45, 42, 300]));

  assert.equal(palette.length, PALETTE_SIZE);
  assert.deepEqual(palette.slice(1), FALLBACK_PALETTE.slice(0, PALETTE_SIZE - 1));
});

test('a small vivid area beats a large grey one', () => {
  const palette = paletteFrom(pixels([120, 120, 120, 900], [40, 90, 230, 100]));

  assert.deepEqual(palette[0], [40, 90, 230]);
});

test('transparent pixels are ignored, and empty input does not crash', () => {
  assert.deepEqual(paletteFrom([200, 30, 30, 0, 200, 30, 30, 10]), FALLBACK_PALETTE);
  assert.deepEqual(paletteFrom([]), FALLBACK_PALETTE);
});

test('the same cover always gives the same palette', () => {
  const cover = pixels([10, 200, 180, 50], [200, 10, 180, 50], [180, 200, 10, 50]);

  assert.deepEqual(paletteFrom(cover), paletteFrom([...cover]));
});

test('no cover gives the fallback palette and no image', async () => {
  const cover = await loadCover('');

  assert.equal(cover.palette, FALLBACK_PALETTE);
  assert.equal(cover.image, null);
});
