// Pinned messages: an admin pins a few of the room's messages, and they stay
// on top of everyone's chat and on the big screen until unpinned. The server
// marks them with pinnedAt (Unix ms) and keeps them in every history it
// sends; these helpers keep them here too. Plain functions, so they can be
// tested without Svelte.

/**
 * The pinned messages, oldest pin first.
 *
 * @param {{pinnedAt?: number}[]} messages
 */
export function pinnedOf(messages) {
  return messages.filter((m) => m.pinnedAt).sort((a, b) => a.pinnedAt - b.pinnedAt);
}

/**
 * Appends a message, keeping at most `limit` unpinned ones: the oldest go,
 * the pinned ones never.
 *
 * @template {{pinnedAt?: number}} M
 * @param {M[]} messages
 * @param {M} message
 * @param {number} limit
 * @returns {M[]}
 */
export function appendKeepingPins(messages, message, limit) {
  const next = [...messages, message];
  let excess = next.filter((m) => !m.pinnedAt).length - limit;
  if (excess <= 0) return next;

  return next.filter((m) => {
    if (excess > 0 && !m.pinnedAt) {
      excess--;
      return false;
    }
    return true;
  });
}
