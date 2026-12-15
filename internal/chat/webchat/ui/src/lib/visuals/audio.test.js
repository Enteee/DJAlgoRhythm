import assert from 'node:assert/strict';
import test from 'node:test';

import { bandEdges } from './audio.js';

test('spectrum bands cover the range in order, each with at least one bin', () => {
  const edges = bandEdges(64, 48000, 2048);

  assert.equal(edges.length, 64);
  for (const [from, to] of edges) {
    assert.ok(from >= 1 && to >= from, `bad band ${from}-${to}`);
    assert.ok(to <= 1023, `band past the last bin: ${to}`);
  }
  for (let i = 1; i < edges.length; i++) {
    assert.ok(edges[i][0] >= edges[i - 1][0], `band ${i} starts before band ${i - 1}`);
  }
  // 16 kHz at ~23.4 Hz per bin.
  assert.ok(edges.at(-1)[1] >= 680 && edges.at(-1)[1] <= 683, `top bin ${edges.at(-1)[1]}`);
});

test('high bands are wider than low ones (log spacing)', () => {
  const edges = bandEdges(32, 48000, 2048);
  const width = ([from, to]) => to - from + 1;

  assert.ok(width(edges.at(-1)) > 10 * width(edges[0]));
});
