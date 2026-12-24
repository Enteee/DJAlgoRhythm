import assert from 'node:assert/strict';
import test from 'node:test';

import { appendKeepingPins, pinnedOf } from './pins.js';

test('the pinned messages come oldest pin first', () => {
  const messages = [
    { id: '1', pinnedAt: 300 },
    { id: '2' },
    { id: '3', pinnedAt: 100 },
    { id: '4', pinnedAt: 0 },
  ];

  assert.deepEqual(
    pinnedOf(messages).map((m) => m.id),
    ['3', '1'],
  );
});

test('appending drops the oldest unpinned messages, never a pinned one', () => {
  const messages = [{ id: '1', pinnedAt: 5 }, { id: '2' }, { id: '3' }];

  assert.deepEqual(
    appendKeepingPins(messages, { id: '4' }, 2).map((m) => m.id),
    ['1', '3', '4'],
  );
  assert.deepEqual(
    appendKeepingPins(messages, { id: '4' }, 5).map((m) => m.id),
    ['1', '2', '3', '4'],
  );
});
