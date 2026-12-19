import assert from 'node:assert/strict';
import test from 'node:test';

import { activityOf, awardText, badgesOf, playingSupporters, presentAwards } from './taste.js';

const taste = {
  songs: [
    { trackId: 'again', title: 'Again', supporters: ['ana'] },
    { trackId: 'again', title: 'Again', supporters: ['ben', 'cleo'] },
  ],
  awards: [
    { kind: 'twins', userIds: ['ana', 'ben'], count: 2 },
    { kind: 'downvoter', userIds: ['zoe'], count: 3 },
  ],
};

test('a song requested twice glows for its latest supporters', () => {
  assert.deepEqual([...playingSupporters(taste, 'again')], ['ben', 'cleo']);
  assert.equal(playingSupporters(taste, '').size, 0);
});

test('nobody is cheered for who is not here', () => {
  const awards = presentAwards(taste, new Set(['ana', 'ben']));

  assert.deepEqual(
    awards.map((award) => award.kind),
    ['twins'],
  );
});

test('badges come in a fixed order and only for people here', () => {
  const people = [
    { id: 'ana', role: 'admin' },
    { id: 'ben', role: 'member' },
  ];
  const badges = badgesOf(people, presentAwards(taste, new Set(['ana', 'ben'])), new Set(['ben']));

  assert.deepEqual(badges.get('ana'), ['admin', 'twins']);
  assert.deepEqual(badges.get('ben'), ['playing', 'twins']);
});

test('every award reads as a sentence', () => {
  const names = new Map([
    ['ana', 'Ana'],
    ['ben', 'Ben'],
    ['zoe', 'Zoe'],
  ]);
  const t = (key, vars) => `${key} ${JSON.stringify(vars)}`;

  assert.match(awardText(taste.awards[0], names, new Map(), t), /awardTwins.*"a":"Ana","b":"Ben"/);
  assert.match(awardText(taste.awards[1], names, new Map(), t), /awardDownvoter.*"name":"Zoe","count":3/);
});

test('activity counts every song someone stood behind or voted down, once each', () => {
  const taste = {
    songs: [
      { supporters: ['ana', 'ben'], downvoters: ['cy'] },
      { supporters: ['ana'], downvoters: ['ana'] },
      { supporters: [], downvoters: [] },
    ],
  };
  const activity = activityOf(taste);
  assert.equal(activity.get('ana'), 2);
  assert.equal(activity.get('ben'), 1);
  assert.equal(activity.get('cy'), 1);
  assert.equal(activityOf(null).size, 0);
});
