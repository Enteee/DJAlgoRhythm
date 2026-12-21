// What the room keeps out, as the Mood panel edits it: styles in words and
// blocked artists. The server keeps them and checks them again
// (internal/core/exclusions.go); these mirror its limits so the panel can
// say no before asking.

/** The most styles the avoid list holds (core.MaxAvoidStyles). */
export const MAX_AVOID_STYLES = 20;
/** The longest a style may be, in characters (core.MaxStyleRunes). */
export const MAX_STYLE_CHARS = 60;

/**
 * A style as the server stores it: trimmed, its spaces closed up.
 *
 * @param {string} text
 */
export function cleanStyle(text) {
  return String(text ?? '')
    .split(/\s+/)
    .filter(Boolean)
    .join(' ');
}

/**
 * Whether the text would go on the list: not empty, not too long, not on it
 * already (regardless of case), and the list not full.
 *
 * @param {readonly string[]} styles the list as it stands
 * @param {string} text what was typed
 */
export function canAddStyle(styles, text) {
  const style = cleanStyle(text);
  if (!style || [...style].length > MAX_STYLE_CHARS) return false;
  if (styles.length >= MAX_AVOID_STYLES) return false;

  const folded = style.toLocaleLowerCase();
  return !styles.some((existing) => existing.toLocaleLowerCase() === folded);
}

/**
 * What unblocking an artist sends: the Spotify ID, or the name for an artist
 * remembered without one.
 *
 * @param {{id?: string, name: string}} artist
 */
export function artistKey(artist) {
  return artist.id || artist.name;
}
