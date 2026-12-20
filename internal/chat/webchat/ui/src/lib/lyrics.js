// Karaoke lyrics for the big screen: where in the song we are, which line is
// sung, and whether the lyrics' timing matches the singing at all.
//
// The server sends the lyrics (LRCLIB, already checked against the version's
// duration) and the playback position whenever it is news. This side counts
// on between those, and checks the timing against the music it hears: while
// a line is sung the voice range carries more of the music's power than in
// the gaps between verses. Correlating the two over half a minute either
// confirms the lyrics (and corrects an offset of a few seconds), or shows they
// belong to a different take, in which case they disappear. Only a poor match
// hides them: a good one whose best fit lies beyond the search window is not
// confirmed, but stays up at the closest offset found.

/** Lines light up this much early: people sing a little ahead. */
export const LEAD_MS = 150;
/** A pause longer than this shows a countdown to the next line. */
export const GAP_MS = 5000;
/** A line without an end marker counts as sung for at most this long. */
export const MAX_LINE_MS = 6000;
/** The check's sampling step. */
export const STEP_MS = 100;
/**
 * How far the check looks for an offset either way. LRCLIB's timing for a
 * remix or a different edit is often a couple of seconds off while the words
 * are right; those should be shifted into place, not hidden.
 */
export const MAX_SHIFT_MS = 4000;
/** At or above this correlation the timing is confirmed... */
export const CONFIRM_SCORE = 0.3;
/** ...below this, with enough to compare, it is wrong... */
export const FAIL_SCORE = 0.15;
/**
 * ...and on the last check, anything short of this. A different take still
 * lines up a little by chance (around 0.2); right words a few seconds off
 * stay well above it even where the best fit is out of reach.
 */
export const KEEP_SCORE = 0.25;
/** Comparing needs this many sung lines in the window... */
export const MIN_LINES = 4;
/** ...and a pause at least this long, or presence is flat and proves nothing. */
export const MIN_GAP_MS = 4000;

/**
 * The oldest a position stamp is believed to be. An honest one is at most a
 * heartbeat (5 s) and a poll old, plus however long a busy page took to get
 * to it; anything older, or from the future, is a clock that is off.
 */
export const MAX_SAMPLE_AGE_MS = 10000;

/**
 * When a position was read, in performance.now() terms: the server stamps it
 * (sampledAtMs, Unix ms), so a page that handles the message late, or a hello
 * handing over a position read seconds ago, still counts on from the right
 * moment. Without a stamp, or with one a clock that is off would give, it is
 * now, as if read on arrival.
 *
 * @param {number | undefined} sampledAtMs
 * @param {number} wallNow Date.now()
 * @param {number} perfNow performance.now()
 * @returns {number}
 */
export function receivedAtFor(sampledAtMs, wallNow = Date.now(), perfNow = performance.now()) {
  if (!sampledAtMs) return perfNow;

  const age = wallNow - sampledAtMs;
  if (age < 0 || age > MAX_SAMPLE_AGE_MS) return perfNow;

  return perfNow - age;
}

/**
 * Where playback is now, counting on from the last position the server sent.
 *
 * @param {{positionMs: number, playing: boolean, receivedAt: number} | null} playback
 * @param {number} now performance.now()
 * @returns {number | null}
 */
export function positionAt(playback, now) {
  if (!playback) return null;

  return playback.positionMs + (playback.playing ? now - playback.receivedAt : 0);
}

/**
 * Index of the last line starting at or before ms, or -1 before the first.
 *
 * @param {Array<{atMs: number}>} lines
 */
function lineIndexAt(lines, ms) {
  let low = 0;
  let high = lines.length - 1;
  let found = -1;

  while (low <= high) {
    const middle = (low + high) >> 1;

    if (lines[middle].atMs <= ms) {
      found = middle;
      low = middle + 1;
    } else {
      high = middle - 1;
    }
  }

  return found;
}

/**
 * What to show at ms: the line being sung, the one after it, and, in a long
 * pause, how long until singing resumes.
 *
 * @param {Array<{atMs: number, text: string}>} lines
 * @param {number} ms song position
 * @returns {{index: number, text: string, next: string, gapMs: number | null}}
 */
export function currentLine(lines, ms, leadMs = LEAD_MS) {
  const at = ms + leadMs;
  const index = lineIndexAt(lines, at);
  const line = index >= 0 ? lines[index] : null;

  let following = index + 1;
  while (following < lines.length && !lines[following].text) following++;
  const next = lines[following] ?? null;

  const silent = !line || !line.text || at - line.atMs > MAX_LINE_MS;
  const untilNext = next ? next.atMs - at : null;
  const gapMs = silent && untilNext !== null && untilNext > GAP_MS ? untilNext : null;

  return {
    index,
    text: silent ? '' : line.text,
    next: next?.text ?? '',
    gapMs,
  };
}

/**
 * 1 where a line is sung, 0 elsewhere, one sample per stepMs from fromMs.
 *
 * @param {Array<{atMs: number, text: string}>} lines
 * @returns {Float32Array}
 */
export function presenceCurve(lines, fromMs, toMs, stepMs = STEP_MS) {
  const curve = new Float32Array(Math.max(0, Math.floor((toMs - fromMs) / stepMs)));

  lines.forEach((line, i) => {
    if (!line.text) return;

    const end = Math.min(lines[i + 1]?.atMs ?? Infinity, line.atMs + MAX_LINE_MS);
    const from = Math.max(0, Math.ceil((line.atMs - fromMs) / stepMs));
    const to = Math.min(curve.length, Math.ceil((end - fromMs) / stepMs));

    for (let sample = from; sample < to; sample++) curve[sample] = 1;
  });

  return curve;
}

/** Pearson correlation of a[i] with b[i + shift] over their overlap. */
function correlation(a, b, shift) {
  let n = 0;
  let sumA = 0;
  let sumB = 0;

  for (let i = Math.max(0, -shift); i < a.length && i + shift < b.length; i++) {
    sumA += a[i];
    sumB += b[i + shift];
    n++;
  }

  if (n < 2) return 0;

  const meanA = sumA / n;
  const meanB = sumB / n;
  let cov = 0;
  let varA = 0;
  let varB = 0;

  for (let i = Math.max(0, -shift); i < a.length && i + shift < b.length; i++) {
    const da = a[i] - meanA;
    const db = b[i + shift] - meanB;
    cov += da * db;
    varA += da * da;
    varB += db * db;
  }

  return varA > 0 && varB > 0 ? cov / Math.sqrt(varA * varB) : 0;
}

/**
 * The shift that best lines the lyrics up with the singing. A positive
 * offsetMs means the singing comes that much after the lyrics' timestamps.
 *
 * @param {Float32Array} presence from presenceCurve
 * @param {ArrayLike<number>} vocal one vocalRatio sample per step, same start
 * @returns {{offsetMs: number, score: number, atEdge: boolean}}
 */
export function align(presence, vocal, stepMs = STEP_MS, maxShiftMs = MAX_SHIFT_MS) {
  const maxShift = Math.round(maxShiftMs / stepMs);
  let best = { shift: 0, score: -Infinity };

  for (let shift = -maxShift; shift <= maxShift; shift++) {
    const score = correlation(presence, vocal, shift);
    if (score > best.score) best = { shift, score };
  }

  return {
    offsetMs: best.shift * stepMs,
    score: best.score,
    atEdge: Math.abs(best.shift) === maxShift,
  };
}

/** Whether a window holds enough contrast to judge: lines and a real pause. */
function decidable(lines, presence, fromMs, toMs, stepMs) {
  const sung = lines.filter((line) => line.text && line.atMs >= fromMs && line.atMs < toMs).length;
  if (sung < MIN_LINES) return false;

  let run = 0;
  let longest = 0;
  for (const sample of presence) {
    run = sample ? 0 : run + 1;
    longest = Math.max(longest, run);
  }

  return longest * stepMs >= MIN_GAP_MS;
}

/**
 * Judges the lyrics' timing from the samples heard so far.
 *
 * - confirmed: the singing follows the lyrics, offsetMs corrects the rest
 * - failed: there was enough to compare, and it does not (or, on the last
 *   check, not clearly enough)
 * - undecidable: singing (or silence) throughout, or a match whose best fit
 *   is at the window's edge; the lyrics stay up, unjudged
 * - pending: not sure yet, keep listening
 *
 * @param {Array<{atMs: number, text: string}>} lines
 * @param {ArrayLike<number>} vocal samples from fromMs, one per stepMs
 * @param {boolean} final whether this is the last chance (the window is spent)
 * @returns {{state: 'pending'|'confirmed'|'failed'|'undecidable', offsetMs: number, score: number}}
 */
export function verdict(lines, vocal, fromMs, final = false, stepMs = STEP_MS) {
  const toMs = fromMs + vocal.length * stepMs;
  const presence = presenceCurve(lines, fromMs, toMs, stepMs);

  if (!decidable(lines, presence, fromMs, toMs, stepMs)) {
    return { state: final ? 'undecidable' : 'pending', offsetMs: 0, score: 0 };
  }

  const { offsetMs, score, atEdge } = align(presence, vocal, stepMs);

  if (score >= CONFIRM_SCORE && !atEdge) return { state: 'confirmed', offsetMs, score };
  if (score < (final ? KEEP_SCORE : FAIL_SCORE)) return { state: 'failed', offsetMs, score };

  return { state: final ? 'undecidable' : 'pending', offsetMs, score };
}
