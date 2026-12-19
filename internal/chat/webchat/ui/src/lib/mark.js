// Everyone's own mark: a two-colour gradient decided by their user ID alone,
// so it stays the same when they change their name. The big screen paints
// their dot with it and their phone shows it next to their name, which is how
// someone finds themselves in the constellation at a glance.
import { hash } from './constellation.js';

/** How far apart, at least and at most, a mark's two hues are (degrees). */
const SECOND_HUE_MIN = 70;
const SECOND_HUE_SPAN = 110;
/** The directions a mark's gradient can run in: eight, 45 degrees apart. */
const DIRECTIONS = 8;
/** A mark's colours: saturated and light, like the crews', so it reads on the wall. */
const MARK_SATURATION = 85;
const MARK_LIGHTNESS = 62;

/**
 * Someone's mark: two hues and the angle the gradient runs at, all from their
 * user ID. The second hash is taken over a different string, so the second
 * hue and the angle do not move in step with the first.
 *
 * @param {string} userId
 * @returns {{from: string, to: string, angle: number}}
 */
export function markOf(userId) {
  const first = hash(userId);
  const second = hash(`${userId}/mark`);
  const hueA = first % 360;
  const hueB = (hueA + SECOND_HUE_MIN + (second % SECOND_HUE_SPAN)) % 360;
  const angle = (Math.floor(second / SECOND_HUE_SPAN) % DIRECTIONS) * (360 / DIRECTIONS);

  return {
    from: `hsl(${hueA} ${MARK_SATURATION}% ${MARK_LIGHTNESS}%)`,
    to: `hsl(${hueB} ${MARK_SATURATION}% ${MARK_LIGHTNESS}%)`,
    angle,
  };
}

/** Someone's mark as a CSS background, for the phone. */
export function markBackground(userId) {
  const { from, to, angle } = markOf(userId);

  return `linear-gradient(${angle}deg, ${from}, ${to})`;
}
