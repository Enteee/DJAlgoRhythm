import assert from 'node:assert/strict';
import test from 'node:test';

import { audible, bandEdges, vocalRatio } from './audio.js';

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

test('the vocal ratio rises when the voice range is loud and falls when the bass is', () => {
  const hzPerBin = 48000 / 2048;
  const frame = (loudFrom, loudTo) => {
    const bins = new Uint8Array(1024).fill(60);
    for (let bin = Math.ceil(loudFrom / hzPerBin); bin <= loudTo / hzPerBin; bin++) bins[bin] = 230;
    return vocalRatio(bins, 48000, 2048);
  };

  const singing = frame(400, 2500);
  const bassline = frame(60, 250);

  assert.ok(singing > 0.8, `singing ${singing}`);
  assert.ok(bassline < 0.2, `bass line ${bassline}`);
  assert.equal(vocalRatio(new Uint8Array(1024), 48000, 2048) > 0, true);
});

test('silence, or music playing elsewhere, is not audible', () => {
  assert.equal(audible(new Uint8Array(1024).fill(3), 48000, 2048), false);
  assert.equal(audible(new Uint8Array(1024).fill(120), 48000, 2048), true);
});
