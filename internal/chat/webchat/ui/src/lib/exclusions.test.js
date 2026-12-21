import assert from 'node:assert/strict';
import test from 'node:test';

import { artistKey, canAddStyle, cleanStyle, MAX_AVOID_STYLES, MAX_STYLE_CHARS } from './exclusions.js';

test('a style is trimmed and its spaces closed up, as the server keeps it', () => {
  assert.equal(cleanStyle('  big \t band  '), 'big band');
  assert.equal(cleanStyle(''), '');
  assert.equal(cleanStyle(undefined), '');
});

test('a style goes on the list once, short enough, while there is room', () => {
  assert.ok(canAddStyle([], 'crooners'));
  assert.ok(!canAddStyle([], '   '), 'empty');
  assert.ok(!canAddStyle(['Big Band'], ' big   band '), 'already on it, regardless of case');
  assert.ok(!canAddStyle([], 'x'.repeat(MAX_STYLE_CHARS + 1)), 'too long');
  assert.ok(canAddStyle([], '🎺'.repeat(MAX_STYLE_CHARS)), 'counted in characters, not code units');

  const full = Array.from({ length: MAX_AVOID_STYLES }, (_, i) => `style ${i}`);
  assert.ok(!canAddStyle(full, 'one more'), 'full');
});

test('an artist is unblocked by its ID, or by name without one', () => {
  assert.equal(artistKey({ id: 'sinatra', name: 'Frank Sinatra' }), 'sinatra');
  assert.equal(artistKey({ id: '', name: 'Dean Martin' }), 'Dean Martin');
});
