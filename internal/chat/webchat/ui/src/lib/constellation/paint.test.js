import assert from 'node:assert/strict';
import test from 'node:test';

import {
  approach,
  boxGradientLine,
  Fader,
  flashColor,
  layoutRuns,
  mixColor,
  parseColor,
  shudderColor,
  toCss,
} from './paint.js';

const close = (a, b, eps = 1) => assert.ok(Math.abs(a - b) <= eps, `${a} ≉ ${b}`);

test('the colours the graph uses parse', () => {
  assert.deepEqual(parseColor('#1db954'), [29, 185, 84, 1]);
  assert.deepEqual(parseColor('#fff'), [255, 255, 255, 1]);
  assert.deepEqual(parseColor('rgb(255 255 255 / 60%)'), [255, 255, 255, 0.6]);
  assert.deepEqual(parseColor('rgba(0, 0, 0, 0.7)'), [0, 0, 0, 0.7]);
  const [r, g, b, a] = parseColor('hsl(120 80% 68%)');
  close(r, 108);
  close(g, 239);
  close(b, 108);
  assert.equal(a, 1);
  assert.equal(toCss([255, 0, 0, 0.5]), 'rgba(255, 0, 0, 0.5)');
  assert.deepEqual(mixColor([0, 0, 0, 0], [100, 200, 50, 1], 0.5), [50, 100, 25, 0.5]);
});

test('a transition approaches its target at the same speed at any frame rate', () => {
  let at30 = 0;
  let at60 = 0;
  for (let i = 0; i < 30; i++) at30 += (1 - at30) * approach(1 / 30, 0.6);
  for (let i = 0; i < 60; i++) at60 += (1 - at60) * approach(1 / 60, 0.6);
  close(at30, at60, 0.001);
  assert.ok(at60 > 0.99);
  assert.equal(approach(0.016, 0), 1);
});

test('a flash pulses to the accent three times, a shudder flickers red once', () => {
  const white = [255, 255, 255, 0.85];
  const accent = [29, 185, 84, 1];
  assert.deepEqual(flashColor(white, accent, 0), white);
  assert.deepEqual(flashColor(white, accent, 500), accent);
  assert.deepEqual(flashColor(white, accent, 2500), accent);
  assert.deepEqual(flashColor(white, accent, 3000), white);
  assert.deepEqual(shudderColor(white, 0), [255, 90, 90, 1]);
  assert.deepEqual(shudderColor(white, 160), [255, 90, 90, 0.4]);
  assert.equal(shudderColor(white, 800), null);
});

test('things fade in, keep being drawn while they fade out, then go', () => {
  const fader = new Fader(400);
  let shown = fader.update(new Map([['a', 'A']]), 200);
  assert.deepEqual(shown, [{ key: 'a', item: 'A', alpha: 0.5 }]);
  shown = fader.update(new Map([['a', 'A2']]), 400);
  assert.equal(shown[0].alpha, 1);
  shown = fader.update(new Map(), 100);
  assert.deepEqual(shown, [{ key: 'a', item: 'A2', alpha: 0.75 }]);
  shown = fader.update(new Map(), 400);
  assert.deepEqual(shown, []);
  // No fade at all.
  assert.equal(new Fader(0).update(new Map([['b', 1]]), 16)[0].alpha, 1);
});

test('a name and its emoji are centred together', () => {
  const measure = (text, size) => [...text].length * size;
  const { width, runs } = layoutRuns(
    [
      { text: '🎂 ', size: 7, kind: 'emoji' },
      { text: 'Mia', size: 10, kind: 'name' },
    ],
    measure,
  );
  assert.equal(width, 44);
  assert.equal(runs[0].x, -22);
  assert.equal(runs[1].x, -8);
});

test('a name gradient follows the box it fills, stretched like the SVG', () => {
  // Horizontal: from the left edge to the right one, through the middle.
  assert.deepEqual(boxGradientLine(0, 0, 100, 20, 0), { x0: 0, y0: 10, x1: 100, y1: 10 });
  // Turned a quarter: top to bottom.
  const down = boxGradientLine(0, 0, 100, 20, 90);
  close(down.x0, 50, 1e-9);
  close(down.y0, 0, 1e-9);
  close(down.y1, 20, 1e-9);
  // 45° in a wide box: the colour follows the box's corners, not the true angle.
  const diagonal = boxGradientLine(0, 0, 100, 20, 45);
  const t = (x, y) =>
    ((x - diagonal.x0) * (diagonal.x1 - diagonal.x0) + (y - diagonal.y0) * (diagonal.y1 - diagonal.y0)) /
    ((diagonal.x1 - diagonal.x0) ** 2 + (diagonal.y1 - diagonal.y0) ** 2);
  close(t(50, 10), 0.5, 1e-9);
  close(t(100, 20), t(100, 20), 1e-9);
  close(t(100, 0), t(0, 20), 1e-9);
});
