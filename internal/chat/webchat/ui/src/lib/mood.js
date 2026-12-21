// The room's mood, set by an admin: it steers the AI DJ's picks and the big
// screen's looks and energy. internal/core/mood.go holds the same codes and
// emojis; a Go test (mood_catalog_test.go) keeps them equal. The words are
// `mood.<code>` in the catalogs.
//
// energy is how lively the wall is in that mood, from 0 to 1: how fast the
// looks move, how hard a kick lands, how bright they glow.

/** @typedef {{ code: string, emoji: string, energy: number }} Mood */

/** Every mood, in menu order. @type {readonly Mood[]} */
export const MOODS = Object.freeze([
  { code: 'lounge', emoji: '🍸', energy: 0.35 },
  { code: 'dinner', emoji: '🍽️', energy: 0.1 },
  { code: 'party', emoji: '🎉', energy: 0.7 },
  { code: 'full-energy', emoji: '⚡', energy: 1 },
  { code: 'cooldown', emoji: '🌙', energy: 0.25 },
  { code: 'christmas', emoji: '🎄', energy: 0.3 },
]);

/** The mood a room is in until the server says otherwise. */
export const DEFAULT_MOOD = 'party';

const BY_CODE = new Map(MOODS.map((mood) => [mood.code, mood]));

/**
 * The mood for a code, the default one for an unknown or missing code.
 *
 * @param {string | undefined | null} code
 * @returns {Mood}
 */
export function moodOf(code) {
  return BY_CODE.get(code ?? '') ?? BY_CODE.get(DEFAULT_MOOD);
}

/**
 * The catalog key of a mood's name.
 *
 * @param {string} code
 */
export function moodKey(code) {
  return `mood.${moodOf(code).code}`;
}
