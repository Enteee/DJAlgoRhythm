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

/**
 * Who of a capped list is on screen: everyone still here who already was,
 * then the rest in their ranked order, up to limit. Someone leaving frees a
 * place for the next in line without reshuffling the others.
 *
 * @param {string[]} visible IDs on screen so far
 * @param {string[]} ranked every ID, the most worth showing first
 * @param {number} limit
 * @returns {string[]}
 */
export function fillShown(visible, ranked, limit) {
  const present = new Set(ranked);
  const kept = visible.filter((id) => present.has(id)).slice(0, limit);
  const taken = new Set(kept);
  for (const id of ranked) {
    if (kept.length >= limit) break;
    if (!taken.has(id)) kept.push(id);
  }
  return kept;
}

/**
 * The next turn of a capped list: count people on screen, picked at random,
 * make way for as many picked at random from who is not, so over a while
 * everyone gets their turn.
 *
 * @param {string[]} shown IDs on screen
 * @param {string[]} ranked every ID
 * @param {number} count how many to swap at most
 * @param {() => number} random in [0, 1)
 * @returns {string[]}
 */
export function swapSome(shown, ranked, count, random = Math.random) {
  const on = new Set(shown);
  const off = ranked.filter((id) => !on.has(id));
  const next = [...shown];
  // Different places each, and whoever just left is not brought straight back.
  const slots = next.map((_, index) => index);
  for (let i = 0; i < count && off.length > 0 && slots.length > 0; i++) {
    const [slot] = slots.splice(Math.floor(random() * slots.length), 1);
    const [incoming] = off.splice(Math.floor(random() * off.length), 1);
    next[slot] = incoming;
  }
  return next;
}

/**
 * How many chips of a wrapped list to show in the height there is: the ones
 * whose bottom edge fits, all of them if they all do, and otherwise one less,
 * to leave room for the "+N" chip. Never fewer than one.
 *
 * @param {number[]} bottoms each chip's bottom edge, in list order (px from the list's top)
 * @param {number} available the list's height (px)
 */
export function capacityFrom(bottoms, available) {
  let fits = 0;
  while (fits < bottoms.length && bottoms[fits] <= available + 0.5) fits++;
  if (fits === bottoms.length) return fits;
  return Math.max(1, fits - 1);
}
