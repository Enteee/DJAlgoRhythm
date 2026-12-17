// The little markup the bot writes in its own messages: links and bold.
// What a person typed is never read for it, brackets and asterisks and all.

/**
 * Markdown-style links as the bot writes them: [visible text](https://…).
 *
 * The label is matched lazily but may itself contain brackets, because track
 * titles routinely do — "Song [Radio Edit]" would otherwise fail to match and
 * show the raw markup.
 *
 * The catalogs carry this rather than bare URLs so that a message reads
 * "Added: Jorja Smith - Be Honest" with the name itself clickable, instead of
 * trailing forty characters of open.spotify.com nobody wants to look at.
 */
const LINK = /\[([^\n]*?)\]\((https?:\/\/[^\s)]+)\)/g;

/**
 * **Bold**, so a song's title stands apart from its artist. Inside, a
 * backslash escapes the next character: titles like "F**k You" reach the
 * chat as "F\*\*k You" (see trackNames in internal/core), and must neither
 * open bold nor show their backslashes.
 */
const STRONG = /\*\*((?:\\.|[^*\\\n])+?)\*\*/g;
const ESCAPED = /\\([\\*])/g;

/** @param {string} text */
const unescape = (text) => text.replace(ESCAPED, '$1');

/**
 * Splits a run of text into plain and bold pieces.
 *
 * @param {string} text
 * @param {string} [href]
 * @returns {Array<{text: string, href?: string, strong?: boolean}>}
 */
function emphasize(text, href) {
  const parts = [];
  let at = 0;
  const push = (piece, strong) => {
    if (!piece) return;
    const part = { text: unescape(piece) };
    if (href) part.href = href;
    if (strong) part.strong = true;
    parts.push(part);
  };

  for (const match of text.matchAll(STRONG)) {
    push(text.slice(at, match.index), false);
    push(match[1], true);
    at = match.index + match[0].length;
  }

  push(text.slice(at), false);

  return parts;
}

/**
 * Splits bot text into plain, bold and linked runs, in order. A link with bold
 * inside becomes consecutive runs sharing its href.
 *
 * Only http and https are matched, and the href never comes from anywhere but
 * this pattern, so there is no javascript: to smuggle in. Applied to the bot's
 * own messages only.
 *
 * @param {string} text
 * @returns {Array<{text: string, href?: string, strong?: boolean}>}
 */
export function linkify(text) {
  const source = String(text ?? '');
  const parts = [];
  let at = 0;

  for (const match of source.matchAll(LINK)) {
    parts.push(...emphasize(source.slice(at, match.index)));
    parts.push(...emphasize(match[1], match[2]));
    at = match.index + match[0].length;
  }

  parts.push(...emphasize(source.slice(at)));

  return parts;
}

/** The same text as it reads, links flattened to their labels, bold to plain. */
export function unlink(text) {
  return linkify(text)
    .map((part) => part.text)
    .join('');
}
