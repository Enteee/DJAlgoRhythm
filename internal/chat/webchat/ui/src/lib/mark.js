// Everyone's own colour: one hue decided by their user ID alone, so it stays
// the same when they change their name. Pen 0 of their drawing draws in it,
// and without a drawing their initial sits on it.
import { hash, scramble } from './constellation.js';

/**
 * A mark's lightness and saturation: light enough for the dark initial on
 * it, saturated enough to read as a colour on the drawing's paper.
 */
const MARK_SATURATION = 80;
const MARK_LIGHTNESS = 58;

/**
 * Someone's colour, from their user ID. The hash is scrambled, so IDs that
 * differ in one character (guest-1, guest-2) do not get neighbouring hues.
 *
 * @param {string} userId
 * @returns {string} a CSS colour
 */
export function markColor(userId) {
  const hue = scramble(hash(userId)) % 360;

  return `hsl(${hue} ${MARK_SATURATION}% ${MARK_LIGHTNESS}%)`;
}
