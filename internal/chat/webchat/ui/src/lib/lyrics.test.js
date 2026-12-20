import assert from 'node:assert/strict';
import test from 'node:test';

import { align, currentLine, positionAt, presenceCurve, receivedAtFor, STEP_MS, verdict } from './lyrics.js';

/** Verses of five lines three seconds apart, then an eight-second break. */
function verses(startMs, count, { lineMs = 3000, perVerse = 5, breakMs = 8000 } = {}) {
  const lines = [];
  let at = startMs;

  for (let verse = 0; verse < count; verse++) {
    for (let line = 0; line < perVerse; line++) {
      lines.push({ atMs: at, text: `verse ${verse} line ${line}` });
      at += lineMs;
    }
    lines.push({ atMs: at, text: '' });
    at += breakMs;
  }

  return lines;
}

/** A deterministic noise source, so the tests never flake. */
function noise(seed) {
  let state = seed;
  return () => {
    state = (state * 1664525 + 1013904223) % 4294967296;
    return state / 4294967296;
  };
}

/** What the analyser would hear: louder voice range while sung, plus noise. */
function heard(lines, fromMs, toMs, singingLateMs, seed = 1) {
  const presence = presenceCurve(
    lines.map((line) => ({ ...line, atMs: line.atMs + singingLateMs })),
    fromMs,
    toMs,
  );
  const random = noise(seed);

  return Array.from(presence, (sung) => 0.25 + 0.3 * sung + 0.15 * random());
}

test('the position counts on while playing and holds while paused', () => {
  assert.equal(positionAt({ positionMs: 1000, playing: true, receivedAt: 500 }, 800), 1300);
  assert.equal(positionAt({ positionMs: 1000, playing: false, receivedAt: 500 }, 800), 1000);
  assert.equal(positionAt(null, 800), null);
});

test('a position counts on from when it was read, not from when it was handled', () => {
  const wall = 1_800_000_000_000;

  // Read just now: as if stamped on arrival.
  assert.equal(receivedAtFor(wall, wall, 50000), 50000);

  // Read 3 s ago (a busy page, or a hello's last position): 3 s further on.
  const late = receivedAtFor(wall - 3000, wall, 50000);
  assert.equal(late, 47000);
  assert.equal(positionAt({ positionMs: 20000, playing: true, receivedAt: late }, 50000), 23000);

  // No stamp (an older server), or a clock that is off: now, as before.
  assert.equal(receivedAtFor(undefined, wall, 50000), 50000);
  assert.equal(receivedAtFor(wall + 2000, wall, 50000), 50000, 'from the future');
  assert.equal(receivedAtFor(wall - 60000, wall, 50000), 50000, 'a minute old');
});

test('the current line lights up slightly early and a long pause counts down', () => {
  const lines = [
    { atMs: 10000, text: 'one' },
    { atMs: 13000, text: 'two' },
    { atMs: 16000, text: '' },
    { atMs: 30000, text: 'three' },
  ];

  assert.deepEqual(currentLine(lines, 5000), { index: -1, text: '', next: 'one', gapMs: null });
  assert.equal(currentLine(lines, 9900).text, 'one', 'the 150 ms lead');
  assert.equal(currentLine(lines, 13500).next, 'three', 'the pause marker is skipped');

  const pause = currentLine(lines, 17000);
  assert.equal(pause.text, '');
  assert.equal(pause.gapMs, 30000 - 17150);
});

test('the check confirms singing that follows the lyrics and finds the offset', () => {
  const lines = verses(5000, 4);
  const vocal = heard(lines, 0, 60000, 700);
  const result = verdict(lines, vocal, 0);

  assert.equal(result.state, 'confirmed', `score ${result.score}`);
  assert.ok(Math.abs(result.offsetMs - 700) <= STEP_MS, `offset ${result.offsetMs}`);
});

test('lyrics of a different take fail', () => {
  const lines = verses(5000, 4);
  // The same song structure, but the singing follows another arrangement.
  const take = verses(9000, 4, { lineMs: 2000, perVerse: 7, breakMs: 3000 });
  const vocal = heard(take, 0, 60000, 0, 7);

  assert.equal(verdict(lines, vocal, 0, true).state, 'failed');
});

test('singing without pauses proves nothing either way', () => {
  const lines = verses(2000, 1, { perVerse: 20, breakMs: 0 });
  const vocal = heard(lines, 0, 60000, 0);

  assert.equal(verdict(lines, vocal, 0).state, 'pending');
  assert.equal(verdict(lines, vocal, 0, true).state, 'undecidable');
});

test('lyrics a few seconds off are shifted into place, not hidden', () => {
  const lines = verses(5000, 4);
  const vocal = heard(lines, 0, 60000, -3000, 3);
  const result = verdict(lines, vocal, 0, true);

  assert.equal(result.state, 'confirmed', `score ${result.score}`);
  assert.ok(Math.abs(result.offsetMs + 3000) <= STEP_MS, `offset ${result.offsetMs}`);
});

test('align reports a shift beyond the window as at the edge', () => {
  const lines = verses(5000, 4);
  const vocal = heard(lines, 0, 60000, 6000);

  assert.equal(align(presenceCurve(lines, 0, 60000), vocal).atEdge, true);
});

test('a good match beyond the window stays up at the closest offset', () => {
  // Verses with breaks long enough that a shift past the window still
  // correlates well: the words are right, the timing is far off.
  const lines = verses(5000, 3, { breakMs: 15000 });
  const vocal = heard(lines, 0, 60000, -5000, 5);
  const result = verdict(lines, vocal, 0, true);

  assert.equal(result.state, 'undecidable', `score ${result.score}, offset ${result.offsetMs}`);
  assert.equal(result.offsetMs, -4000);
});
