import { test } from 'node:test';
import assert from 'node:assert/strict';

import { HOLD_PX, holdOffTop } from './holdtop.js';

/** A window that only scrolls, enough for holdOffTop. */
function fakeWindow() {
  const classes = new Set();
  const listeners = new Map();
  const win = {
    scrollY: 0,
    document: { documentElement: { classList: { add: (c) => classes.add(c), remove: (c) => classes.delete(c) } } },
    scrollTo: (_x, y) => (win.scrollY = y),
    addEventListener: (type, fn) => listeners.set(type, fn),
    removeEventListener: (type) => listeners.delete(type),
    scroll(y) {
      win.scrollY = y;
      listeners.get('scroll')?.();
    },
  };

  return { win, classes, listeners };
}

test('the page is held off its top, and put back when it gets there', () => {
  const { win, classes } = fakeWindow();
  const undo = holdOffTop(win);

  assert.equal(win.scrollY, HOLD_PX);
  assert.ok(classes.has('hold-top'));

  win.scroll(0);
  assert.equal(win.scrollY, HOLD_PX, 'reaching the top must not stick');

  win.scroll(2);
  assert.equal(win.scrollY, 2, 'further down is left alone');

  undo();
  assert.ok(!classes.has('hold-top'));
  win.scroll(0);
  assert.equal(win.scrollY, 0, 'undone, the top is the top again');
});
