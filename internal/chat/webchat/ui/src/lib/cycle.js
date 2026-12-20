// The big screen shows someone's emoji one at a time, in turn, rather than
// a row of them after a name: their profile labels before it, the badges the
// room gave them after it, in the constellation and the people chips alike.

/** How long each emoji shows before the next. */
export const CYCLE_MS = 3000;

/**
 * The one item of a list to show at a step, or undefined for an empty list.
 * Each key starts from a different item, so a room full of names does not
 * change all at once.
 *
 * @template T
 * @param {T[]} list
 * @param {number} step counts up every CYCLE_MS
 * @param {number} offset per person, e.g. a hash of their ID
 * @returns {T | undefined}
 */
export function oneAt(list, step, offset) {
  if (!list?.length) return undefined;
  return list[(((step + offset) % list.length) + list.length) % list.length];
}
