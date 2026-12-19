// Which languages a rotating page cycles through, and which comes next. Plain
// functions, kept apart from i18n.svelte.js (which needs Svelte's runes) so
// they can be tested on their own.

/**
 * The rotation for a list of codes: only languages we carry, each once, in
 * menu order. An empty or unusable list gives every language, so a rotation
 * is never empty.
 *
 * @param {string[] | null | undefined} codes
 * @param {string[]} menu every language we carry, in menu order
 * @returns {string[]}
 */
export function rotationFrom(codes, menu) {
  const wanted = new Set(codes ?? []);
  const rotation = menu.filter((code) => wanted.has(code));

  return rotation.length > 0 ? rotation : [...menu];
}

/**
 * The language after `current` in the rotation, wrapping at the end. A
 * language that is not in the rotation (it was just taken out) goes to the
 * first one.
 *
 * @param {string[]} rotation never empty
 * @param {string} current
 */
export function nextIn(rotation, current) {
  const at = rotation.indexOf(current);

  return rotation[(at + 1) % rotation.length];
}
