import { test } from 'node:test';
import assert from 'node:assert/strict';
import { linkify, unlink } from './markup.js';

test('a bold, linked title and a plain artist', () => {
  assert.deepEqual(linkify('🎵 Found: [**September**](https://x/t) · Earth, Wind & Fire'), [
    { text: '🎵 Found: ' },
    { text: 'September', href: 'https://x/t', strong: true },
    { text: ' · Earth, Wind & Fire' },
  ]);
});

test('escaped asterisks neither open bold nor show their backslashes', () => {
  assert.deepEqual(linkify('[**F\\*\\*k You**](https://x/t) · CeeLo Green'), [
    { text: 'F**k You', href: 'https://x/t', strong: true },
    { text: ' · CeeLo Green' },
  ]);
});

test('a lone pair of asterisks stays as written', () => {
  assert.deepEqual(linkify('Added: [CeeLo Green - F**k You](https://x/t)'), [
    { text: 'Added: ' },
    { text: 'CeeLo Green - F**k You', href: 'https://x/t' },
  ]);
});

test('bold and plain mixed inside one link share its href', () => {
  assert.deepEqual(linkify('[**A** b](https://x/)'), [
    { text: 'A', href: 'https://x/', strong: true },
    { text: ' b', href: 'https://x/' },
  ]);
});

test('only http links are links', () => {
  assert.deepEqual(linkify('[x](javascript:alert(1))'), [{ text: '[x](javascript:alert(1))' }]);
});

test('unlink reads as the text shows', () => {
  assert.equal(unlink('Found: [**Song \\* 2**](https://x/) · Artist'), 'Found: Song * 2 · Artist');
});
