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
