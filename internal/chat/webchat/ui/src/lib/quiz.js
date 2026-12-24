// The song quiz as the pages show it. The server hides the song itself while
// a round is guessed (room.svelte.js gets no title, artist or cover then);
// these only read the quiz state it sends.

/** Whether a round's song is hidden and being guessed. */
export function guessing(quiz) {
  return !!quiz?.on && quiz.phase === 'guessing';
}

/** Whether a round has just been revealed. */
export function revealed(quiz) {
  return !!quiz?.on && quiz.phase === 'revealed';
}

/** Whole seconds until atMs (Unix milliseconds), never below zero. */
export function secondsUntil(atMs, nowMs) {
  if (!atMs) return 0;
  return Math.max(0, Math.ceil((atMs - nowMs) / 1000));
}

/** m:ss for a number of seconds. */
export function clock(seconds) {
  const s = Math.max(0, Math.floor(seconds));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

/** The first n places of the night's scores, with ties sharing a place. */
export function places(scores, n = 5) {
  const out = [];
  let place = 0;
  let last = null;
  for (const [i, score] of (scores ?? []).entries()) {
    if (score.points !== last) {
      place = i + 1;
      last = score.points;
    }
    if (out.length >= n) break;
    out.push({ ...score, place });
  }
  return out;
}
