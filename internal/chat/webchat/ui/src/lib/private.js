// Private messages between guests: which ones are still unread here, and
// the marker that remembers how far this browser has read.
//
// Message IDs are a sequence, so "read up to" is one number. A browser that
// lost its marker (a captive-portal sheet forgets everything) counts all of
// them as unread, which errs on the side of showing them.

/** Where this browser remembers the last private message it has seen. */
export const SEEN_KEY = 'djalgorhythm.privateSeen';

/** The sequence number of a message ID, 0 when it is not one. */
export function sequenceOf(id) {
  const n = Number.parseInt(id, 10);
  return Number.isFinite(n) ? n : 0;
}

/** Whether a message is a guest's private message, as opposed to the bot's. */
export function isDirect(message) {
  return !!message?.recipientId;
}

/**
 * The private messages to selfId from others, posted after seen, in order.
 *
 * @param {Array<object>} messages
 * @param {string} selfId
 * @param {number} seen
 */
export function unreadPrivate(messages, selfId, seen) {
  if (!selfId) return [];
  return messages.filter(
    (m) => isDirect(m) && m.recipientId === selfId && m.senderId !== selfId && sequenceOf(m.id) > seen,
  );
}

/** The marker after seeing message id: it only ever moves forward. */
export function nextSeen(seen, id) {
  return Math.max(seen, sequenceOf(id));
}

/** The other person of a private message, from selfId's side. */
export function otherParty(message, selfId) {
  if (message.senderId === selfId) {
    return { id: message.recipientId, name: message.recipientName };
  }
  return { id: message.senderId, name: message.senderName };
}

/** Reads the marker; 0 when there is none or storage is unavailable. */
export function loadSeen(storage) {
  try {
    return sequenceOf(storage?.getItem(SEEN_KEY) ?? '0');
  } catch {
    return 0;
  }
}

/** Saves the marker, quietly doing nothing where storage is unavailable. */
export function saveSeen(storage, seen) {
  try {
    storage?.setItem(SEEN_KEY, String(seen));
  } catch {
    // Private browsing or a full disk: the counter simply forgets.
  }
}

/** At most this many names are suggested while typing @. */
export const MAX_SUGGESTIONS = 6;

/**
 * What is being typed after a leading @, or null when the text is not one
 * being typed: "@mi" gives "mi", "@" gives "", "hi @mi" gives null.
 *
 * @param {string} text
 */
export function mentionQuery(text) {
  if (!text.startsWith('@') || text.includes('\n')) return null;
  return text.slice(1);
}

/**
 * The people whose name starts with the query (case and accents aside),
 * those whose name merely contains it after them, shortest name first.
 *
 * @param {Array<{id: string, name: string}>} people already only those one may write to
 * @param {string} query
 */
export function suggestPeople(people, query) {
  const q = fold(query);
  const starts = people.filter((p) => fold(p.name).startsWith(q));
  const contains = people.filter((p) => !fold(p.name).startsWith(q) && fold(p.name).includes(q));
  const byLength = (a, b) => a.name.length - b.name.length || a.name.localeCompare(b.name);
  return [...starts.sort(byLength), ...contains.sort(byLength)].slice(0, MAX_SUGGESTIONS);
}

/**
 * A message typed as "@Name rest": the person (the longest name that fits,
 * so "Anna Lena" wins over "Anna") and the rest. Null when it names nobody.
 *
 * @param {string} text
 * @param {Array<{id: string, name: string}>} people
 */
export function resolveMention(text, people) {
  const query = mentionQuery(text);
  if (query === null) return null;
  const folded = fold(query);
  const match = people
    .filter((p) => folded === fold(p.name) || folded.startsWith(`${fold(p.name)} `))
    .sort((a, b) => b.name.length - a.name.length)[0];
  if (!match) return null;
  return { user: match, rest: query.slice(match.name.length).trim() };
}

/**
 * The person typed so far once it can only be them: their whole name and a
 * space, and nobody else's name goes on from there ("@Anna " waits while
 * Anna Lena is here). Null until then.
 *
 * @param {string} text
 * @param {Array<{id: string, name: string}>} people
 */
export function settledMention(text, people) {
  const mention = resolveMention(text, people);
  if (!mention || text.length <= mention.user.name.length + 1) return null;
  const q = fold(text.slice(1));
  const longer = people.some((p) => p.id !== mention.user.id && fold(p.name).startsWith(q));
  return longer ? null : mention;
}

/** Lowercase without accents, so "@zoe" finds Zoë. */
function fold(s) {
  return s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
}
