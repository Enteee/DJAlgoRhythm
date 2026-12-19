import assert from 'node:assert/strict';
import test from 'node:test';

import {
  loadSeen,
  mentionQuery,
  nextSeen,
  otherParty,
  resolveMention,
  saveSeen,
  settledMention,
  suggestPeople,
  unreadPrivate,
} from './private.js';

const ME = 'u_me';

const messages = [
  { id: '1', kind: 'user', senderId: 'u_mia', text: 'public' },
  { id: '2', kind: 'bot', private: true, text: 'the bot, only to me' },
  { id: '3', kind: 'user', private: true, senderId: 'u_mia', recipientId: ME, text: 'hi' },
  { id: '4', kind: 'user', private: true, senderId: ME, recipientId: 'u_mia', text: 'mine' },
  { id: '12', kind: 'user', private: true, senderId: 'u_jo', recipientId: ME, text: 'later' },
];

test('unread are the private messages to me from others after the marker', () => {
  assert.deepEqual(
    unreadPrivate(messages, ME, 0).map((m) => m.id),
    ['3', '12'],
  );
  assert.deepEqual(
    unreadPrivate(messages, ME, 3).map((m) => m.id),
    ['12'],
  );
  assert.deepEqual(unreadPrivate(messages, ME, 12), []);
  assert.deepEqual(unreadPrivate(messages, '', 0), []);
});

test('the marker compares numbers, not strings, and only moves forward', () => {
  assert.equal(nextSeen(3, '12'), 12);
  assert.equal(nextSeen(12, '4'), 12);
  assert.equal(nextSeen(0, 'nonsense'), 0);
});

test('the other party is whoever I am not', () => {
  assert.deepEqual(otherParty({ senderId: ME, recipientId: 'u_mia', recipientName: 'Mia' }, ME), {
    id: 'u_mia',
    name: 'Mia',
  });
  assert.deepEqual(otherParty({ senderId: 'u_jo', senderName: 'Jo', recipientId: ME }, ME), {
    id: 'u_jo',
    name: 'Jo',
  });
});

test('the marker survives a missing or broken storage', () => {
  const store = new Map();
  const storage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v) };
  assert.equal(loadSeen(storage), 0);
  saveSeen(storage, 7);
  assert.equal(loadSeen(storage), 7);

  const broken = {
    getItem() {
      throw new Error('denied');
    },
    setItem() {
      throw new Error('denied');
    },
  };
  assert.equal(loadSeen(broken), 0);
  saveSeen(broken, 7);
  assert.equal(loadSeen(undefined), 0);
});

const PEOPLE = [
  { id: 'a', name: 'Anna' },
  { id: 'al', name: 'Anna Lena' },
  { id: 'z', name: 'Zoë' },
  { id: 'j', name: 'Hanna' },
];

test('@ starts a mention only at the very start', () => {
  assert.equal(mentionQuery('@an'), 'an');
  assert.equal(mentionQuery('@'), '');
  assert.equal(mentionQuery('hi @an'), null);
  assert.equal(mentionQuery('@an\nx'), null);
});

test('suggestions: names starting with it first, then containing it, shortest first', () => {
  assert.deepEqual(
    suggestPeople(PEOPLE, 'an').map((p) => p.id),
    ['a', 'al', 'j'],
  );
  assert.deepEqual(
    suggestPeople(PEOPLE, 'zoe').map((p) => p.id),
    ['z'],
  );
  assert.equal(suggestPeople(PEOPLE, '').length, 4);
  assert.deepEqual(suggestPeople(PEOPLE, 'Zoë hi'), []);
  assert.deepEqual(
    suggestPeople(PEOPLE, 'anna ').map((p) => p.id),
    ['al'],
  );
});

test('a typed @Name picks the longest name that fits and keeps the rest', () => {
  assert.deepEqual(resolveMention('@anna lena see you', PEOPLE), {
    user: PEOPLE[1],
    rest: 'see you',
  });
  assert.deepEqual(resolveMention('@Anna hi', PEOPLE), { user: PEOPLE[0], rest: 'hi' });
  assert.deepEqual(resolveMention('@zoe', PEOPLE), { user: PEOPLE[2], rest: '' });
  assert.equal(resolveMention('@annabel hi', PEOPLE), null);
  assert.equal(resolveMention('hello', PEOPLE), null);
});

test('a typed name settles only once no other name goes on from there', () => {
  assert.equal(settledMention('@Anna', PEOPLE), null);
  assert.equal(settledMention('@Anna ', PEOPLE), null);
  assert.deepEqual(settledMention('@Anna Lena ', PEOPLE), { user: PEOPLE[1], rest: '' });
  assert.deepEqual(settledMention('@Anna h', PEOPLE), { user: PEOPLE[0], rest: 'h' });
  assert.deepEqual(settledMention('@zoe ', PEOPLE), { user: PEOPLE[2], rest: '' });
});
