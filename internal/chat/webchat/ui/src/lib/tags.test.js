import assert from 'node:assert/strict';
import test from 'node:test';

import { GROUPS, known, pronounOf, TAGS, tagsIn, toggle } from './tags.js';

test('every label is in a group, once, and every group has labels', () => {
  const codes = TAGS.map((tag) => tag.code);
  assert.equal(new Set(codes).size, codes.length);
  for (const tag of TAGS) assert.ok(GROUPS.includes(tag.group), tag.code);
  for (const group of GROUPS) assert.ok(tagsIn(group).length > 0, group);
});

test('one label per group, except languages, which add up', () => {
  let selected = [];
  for (const code of ['hi', 'birthday', 'fr', 'de']) selected = toggle(selected, code);
  assert.deepEqual(selected, ['hi', 'birthday', 'fr', 'de']);

  // Another from a group replaces the first.
  assert.deepEqual(toggle(selected, 'music'), ['birthday', 'fr', 'de', 'music']);
  assert.deepEqual(toggle(['single'], 'taken'), ['taken']);
  assert.deepEqual(toggle(selected, 'bride'), ['hi', 'fr', 'de', 'bride']);
});

test('a tap takes a label off, an unknown one changes nothing', () => {
  assert.deepEqual(toggle(['hi', 'fr'], 'hi'), ['fr']);
  assert.deepEqual(toggle(['hi'], 'nonsense'), ['hi']);
});

test('unknown labels are dropped and the rest keep catalog order', () => {
  assert.deepEqual(
    known(['fr', 'nonsense', 'hi']).map((tag) => tag.code),
    ['hi', 'fr'],
  );
  assert.deepEqual(known(undefined), []);
});

test('every label and group has words in the reference catalog', async () => {
  const { default: en } = await import('./locales/en.js');
  for (const tag of TAGS) assert.ok(en[`tag.${tag.code}`], tag.code);
  for (const group of GROUPS) assert.ok(en[`tagGroup.${group}`], group);
});

test('someone’s pronouns are found among their labels, or none', () => {
  assert.equal(pronounOf(['hi', 'they', 'fr'])?.code, 'they');
  assert.equal(pronounOf(['hi', 'fr']), undefined);
  assert.equal(pronounOf(undefined), undefined);
});
