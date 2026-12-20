import assert from 'node:assert/strict';
import test from 'node:test';

import { activityOf, awardParts, awardText, badgesOf, centredCrew, newLikes, pairSong, crewMembership, dancePairs, dancingPairs, partnersOf, playingRequester, playingSupporters, presentAwards, requesterOf } from './taste.js';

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
  const badges = badgesOf(people, new Set(['ben']));

  // No award emoji: the award line shows who holds them.
  // Admins wear no badge of their own.
  assert.deepEqual(badges.get('ana'), []);
  assert.deepEqual(badges.get('ben'), ['playing']);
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

/** A link between a and b, for crew tests. */
function linked(a, b) {
  return { a, b, weight: 1 };
}

test('a crew held together by someone who left loses the two left without a line between them', () => {
  // ana - ben - cleo, all three a crew, but ben has gone.
  const crewTaste = { crews: [{ id: 'c1', members: ['ana', 'ben', 'cleo'] }], edges: [linked('ana', 'ben'), linked('ben', 'cleo')] };
  assert.equal(crewMembership(crewTaste, new Set(['ana', 'ben', 'cleo'])).get('ana'), 'c1');
  assert.equal(crewMembership(crewTaste, new Set(['ana', 'cleo'])).size, 0);
});

test('a crew splits into the groups still tied together, and keeps those big enough', () => {
  // Two triangles that only met through dan, who has gone.
  const edges = [
    linked('a1', 'a2'), linked('a2', 'a3'), linked('a1', 'a3'),
    linked('b1', 'b2'), linked('b2', 'b3'), linked('b1', 'b3'),
    linked('a3', 'dan'), linked('dan', 'b1'),
    linked('lone', 'dan'),
  ];
  const crewTaste = { crews: [{ id: 'c1', members: ['a1', 'a2', 'a3', 'b1', 'b2', 'b3', 'dan', 'lone'] }], edges };
  const present = new Set(['a1', 'a2', 'a3', 'b1', 'b2', 'b3', 'lone']);
  const crews = crewMembership(crewTaste, present);
  for (const id of ['a1', 'a2', 'a3', 'b1', 'b2', 'b3']) assert.equal(crews.get(id), 'c1', `${id} lost its crew`);
  assert.equal(crews.has('lone'), false, 'lone was only tied to the crew through dan');
});

test('nobody wears a crew without a taste map', () => {
  assert.equal(crewMembership(null, new Set(['ana'])).size, 0);
});

test('the playing song’s requester comes from the taste map', () => {
  const taste = { songs: [{ trackId: 't1', requester: 'u_mia' }, { trackId: 't2' }] };
  assert.equal(requesterOf(taste, 't1'), 'u_mia');
  assert.equal(requesterOf(taste, 't2'), '');
  assert.equal(requesterOf(taste, 'nope'), '');
  assert.equal(requesterOf(null, 't1'), '');
  assert.equal(requesterOf(taste, ''), '');
});

test("the playing song's requester is its latest entry's", () => {
  const songs = [
    { trackId: 't1', requester: 'ana', supporters: ['ana'] },
    { trackId: 't1', requester: 'ben', supporters: ['ben'] },
    { trackId: 't2', supporters: ['cleo'] },
  ];
  assert.equal(playingRequester({ songs }, 't1'), 'ben');
  assert.equal(playingRequester({ songs }, 't2'), '');
  assert.equal(playingRequester({ songs }, ''), '');
  assert.equal(playingRequester(null, 't1'), '');
});

test('an award comes in parts, each person where the language puts them', () => {
  const t = (key, vars) => (key === 'screen.awardTwins' ? `Twins: ${vars.a} & ${vars.b}, ${vars.count}` : `${vars.name} downvoted ${vars.count}`);
  assert.deepEqual(awardParts({ kind: 'twins', userIds: ['ana', 'ben'], count: 2 }, new Map(), t), [
    { text: 'Twins: ' },
    { person: 'ana' },
    { text: ' & ' },
    { person: 'ben' },
    { text: ', 2' },
  ]);
  assert.deepEqual(awardParts({ kind: 'downvoter', userIds: ['zoe'], count: 3 }, new Map(), t), [{ person: 'zoe' }, { text: ' downvoted 3' }]);
});

test('the centred crew is the requester, then their crew', () => {
  const crewOf = new Map([
    ['ana', 'c1'],
    ['ben', 'c2'],
    ['cleo', 'c1'],
    ['dan', 'c1'],
  ]);
  assert.deepEqual(centredCrew('cleo', crewOf), ['cleo', 'ana', 'dan']);
  assert.deepEqual(centredCrew('zoe', crewOf), [], 'a requester in no crew centres nobody');
  assert.deepEqual(centredCrew('', crewOf), []);
});

test('a like is someone new among a song’s supporters, to its requester', () => {
  const before = { songs: [{ trackId: 't1', requester: 'ana', supporters: ['ana', 'ben'] }, { trackId: 't2', supporters: [] }] };
  const after = {
    songs: [
      { trackId: 't1', requester: 'ana', supporters: ['ana', 'ben', 'cleo'] },
      { trackId: 't2', supporters: ['dan'] },
      { trackId: 't3', requester: 'eva', supporters: ['eva', 'finn'] },
    ],
  };
  assert.deepEqual(newLikes(before, after), [
    { from: 'cleo', to: 'ana', trackId: 't1' },
    { from: 'finn', to: 'eva', trackId: 't3' },
  ]);
  assert.deepEqual(newLikes(null, after), [], 'the first map is not news');
});

test('dancing together names the pairs the wall joins, strongest first', () => {
  // A wheel: ana is tied to everyone, the wall gives everyone one line,
  // their dance partner: ana dances with ben, her strongest; the others,
  // tied only to her, dance with nobody.
  const taste = {
    edges: [
      { a: 'ana', b: 'ben', weight: 4 },
      { a: 'ana', b: 'cat', weight: 3 },
      { a: 'ana', b: 'dan', weight: 2 },
      { a: 'ana', b: 'eve', weight: 1 },
      { a: 'ben', b: 'gone', weight: 9 },
    ],
  };
  const here = new Set(['ana', 'ben', 'cat', 'dan', 'eve']);

  const pairs = dancingPairs(taste, here, here);
  assert.deepEqual(
    pairs.map((pair) => pair.userIds),
    [['ana', 'ben']],
    'someone who left dances with nobody, and ana has one partner',
  );
  assert.equal(pairs[0].kind, 'dancing');

  // A pair shows on the line only while the wall shows both of them.
  assert.deepEqual(dancingPairs(taste, here, new Set(['ana', 'cat'])), []);
});

test('a dancing pair reads as a sentence with both people', () => {
  const t = (key, vars) => (key === 'screen.awardDancing' ? `Dancing together: ${vars.a} & ${vars.b}` : key);
  const parts = awardParts({ kind: 'dancing', userIds: ['ana', 'ben'], count: 2 }, new Map(), t);
  assert.deepEqual(parts, [{ text: 'Dancing together: ' }, { person: 'ana' }, { text: ' & ' }, { person: 'ben' }]);
});

test('a pair’s song is the one fewest others stood behind', () => {
  const songs = new Map([
    ['hit', { supporters: ['a', 'b', 'c', 'd', 'e'] }],
    ['niche', { supporters: ['a', 'b'] }],
    ['mid', { supporters: ['a', 'b', 'c'] }],
  ]);
  const hash = (text) => [...text].reduce((h, ch) => (h * 31 + ch.charCodeAt(0)) | 0, 0) >>> 0;
  assert.equal(pairSong(['hit', 'niche', 'mid'], songs, 'a|b', hash), 'niche');
  assert.equal(pairSong([], songs, 'a|b', hash), null);
});

test('partners are the people the wall joins someone to, strongest first', () => {
  const taste = {
    edges: [
      { a: 'ana', b: 'ben', weight: 1 },
      { a: 'cat', b: 'ana', weight: 3 },
      { a: 'ben', b: 'cat', weight: 2 },
      { a: 'ana', b: 'gone', weight: 9 },
    ],
  };
  const here = new Set(['ana', 'ben', 'cat']);

  // One partner each: ana and cat (their strongest), ben with nobody left.
  assert.deepEqual(partnersOf(taste, 'ana', here), ['cat'], 'whoever left is nobody to dance with');
  assert.deepEqual(partnersOf(taste, 'ben', here), []);
  assert.deepEqual(partnersOf(taste, 'dan', here), [], 'someone not here dances with nobody');
  assert.deepEqual(partnersOf(null, 'ana', here), []);
});

test('the phone and the wall agree on who dances with whom', () => {
  const taste = {
    edges: [
      { a: 'ana', b: 'ben', weight: 3 },
      { a: 'ben', b: 'cat', weight: 2 },
      { a: 'cat', b: 'dan', weight: 1 },
    ],
  };
  const here = new Set(['ana', 'ben', 'cat', 'dan']);
  const pairs = dancePairs(taste, here).map((edge) => [edge.a, edge.b]);
  assert.deepEqual(pairs, [
    ['ana', 'ben'],
    ['cat', 'dan'],
  ]);
  for (const [a, b] of pairs) {
    assert.deepEqual(partnersOf(taste, a, here), [b]);
    assert.deepEqual(partnersOf(taste, b, here), [a]);
  }
});
