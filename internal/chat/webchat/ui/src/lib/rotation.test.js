import assert from 'node:assert/strict';
import test from 'node:test';

import { nextIn, rotationFrom } from './rotation.js';

const MENU = ['en', 'de', 'de-ch', 'fr', 'it'];

test('a rotation keeps menu order, drops what we do not carry and is never empty', () => {
  assert.deepEqual(rotationFrom(['fr', 'de-ch', 'fr', 'klingon'], MENU), ['de-ch', 'fr']);
  assert.deepEqual(rotationFrom([], MENU), MENU);
  assert.deepEqual(rotationFrom(null, MENU), MENU);
  assert.deepEqual(rotationFrom(['klingon'], MENU), MENU);
});

test('the next language wraps, and one taken out goes to the first', () => {
  assert.equal(nextIn(['de-ch', 'fr'], 'de-ch'), 'fr');
  assert.equal(nextIn(['de-ch', 'fr'], 'fr'), 'de-ch');
  assert.equal(nextIn(['de-ch', 'fr'], 'en'), 'de-ch', 'a language no longer in the set starts it over');
  assert.equal(nextIn(['fr'], 'fr'), 'fr', 'a rotation of one stays put');
});
