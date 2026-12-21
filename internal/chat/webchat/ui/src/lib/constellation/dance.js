// How everyone on the wall dances: a beat that follows the kick drum, and a
// move of their own on it. Pure, so the frame loop (Constellation.svelte)
// keeps one groove and asks for each person's pose, and render.js only
// applies it.
//
// The kicks set the tempo (an average of the gaps between them, folded into
// dance tempo) and pull the beat into line, so the steps land on the music;
// between kicks the beat runs on at that tempo, so a missed kick does not
// stop anyone. Without music it idles at DEFAULT_BEAT_MS. Every few bars
// someone turns to a new heading on their own beat and holds it, sometimes
// with a spin, and their name swings round them on a beat of its own (turnOf).

/** The beat when no kick has said otherwise: 120 bpm. */
export const DEFAULT_BEAT_MS = 500;
/** The tempo a gap between kicks is folded into, by halving or doubling: 70 to 170 bpm. */
const SLOWEST_BEAT_MS = 857;
const FASTEST_BEAT_MS = 353;
/** How much of a new gap goes into the tempo. */
const TEMPO_FOLLOW = 0.3;
/** How far a kick pulls the beat onto itself (1 = straight onto it). */
const PHASE_PULL = 0.5;
/** A gap longer than this is a pause, not a tempo. */
const LONGEST_GAP_MS = 2000;

/**
 * A beat that follows the kicks.
 *
 * @returns {{ beats: number, beatMs: number, lastKick: number }}
 */
export function createGroove() {
  return { beats: 0, beatMs: DEFAULT_BEAT_MS, lastKick: -Infinity };
}

/** A gap between kicks as a beat in dance tempo, or null if it is a pause. */
export function foldGap(gap) {
  if (!(gap > 0) || gap > LONGEST_GAP_MS) return null;
  let beat = gap;
  while (beat > SLOWEST_BEAT_MS) beat /= 2;
  while (beat < FASTEST_BEAT_MS) beat *= 2;
  return beat;
}

/**
 * Moves the groove on by one frame, in place, and returns it.
 *
 * @param {{ beats: number, beatMs: number, lastKick: number }} groove
 * @param {number} now ms
 * @param {number} dtMs ms since the last frame
 * @param {boolean} hit whether a kick landed this frame
 */
export function stepGroove(groove, now, dtMs, hit) {
  groove.beats += dtMs / groove.beatMs;
  if (hit) {
    const beat = foldGap(now - groove.lastKick);
    if (beat) groove.beatMs += (beat - groove.beatMs) * TEMPO_FOLLOW;
    groove.lastKick = now;
    groove.beats += (Math.round(groove.beats) - groove.beats) * PHASE_PULL;
  }
  return groove;
}

/** How much everyone dances in the calmest mood, and how much more at full energy. */
const DANCE_FLOOR = 0.08;
const DANCE_RANGE = 1.17;
/** How steeply the dancing rises with energy: a dinner barely sways, a party goes off. */
const DANCE_CURVE = 1.5;

/**
 * How much everyone dances in a mood: from about 0.1 at a dinner to 1.25 at
 * full energy (mood.js has the energies). The playing song's people more.
 *
 * @param {number} energy the mood's energy, 0-1
 */
export function danceAmount(energy) {
  const e = Math.min(1, Math.max(0, energy));
  return DANCE_FLOOR + DANCE_RANGE * e ** DANCE_CURVE;
}

/** The moves, one per person by their hash. */
export const MOVES = Object.freeze(['bob', 'sway', 'wiggle', 'pogo']);

/** How far a bob or a pogo lifts, in local px (a dot is 7 to 10 across). */
const BOB_LIFT = 18;
const POGO_LIFT = 28;
/** How far a sway leans, in radians, and a wiggle steps sideways, in px. */
const SWAY_LEAN = 0.75;
const WIGGLE_STEP = 15;
/** How much a kick squashes a dot flat (and the landing after a hop), and pops it bigger. */
const SQUASH = 0.4;
const POP = 0.45;
/** How far the highs shiver someone, in px. */
const SHIVER = 4;
/** The most of a beat someone is late by, so a crowd is not a drill team. */
const LATE = 0.12;

/**
 * Turns: every so many beats, on the person's own beat of the cycle, someone
 * turns to a new heading and holds it until the next turn. The more someone
 * dances, the more often: the playing song's people in a lively mood on
 * every beat, a party every other, a calm room every bar or two.
 */
const TURN_EVERY = Object.freeze([
  { from: 1.2, beats: 1 },
  { from: 0.75, beats: 2 },
  { from: 0.4, beats: 4 },
  { from: 0, beats: 8 },
]);
/** How many beats a turn takes; a calm one twice that. */
const TURN_BEATS = 1;
const TURN_CALM_BELOW = 0.75;

/** How many headings round the circle someone can turn to: any way at all, upside down included. */
export const HEADINGS = 24;

/** An ease in and out, 0-1. */
const ease = (x) => x * x * (3 - 2 * x);

/** A well-mixed unsigned integer from a seed and a cycle number. */
function mix(seed, cycle) {
  let h = Math.imul(seed ^ Math.imul(cycle, 0x9e3779b1), 0x85ebca6b);
  h ^= h >>> 13;
  h = Math.imul(h, 0xc2b2ae35);
  return (h ^ (h >>> 16)) >>> 0;
}

/**
 * Someone's heading, in radians from 0 up to a whole turn: where their last
 * turn left them, or on the way to the next. One turn in `flourish` adds a
 * whole spin.
 *
 * @param {number} seed a stable hash of the person (and of what turns)
 * @param {number} t their beats, late as they are
 * @param {number} amount how much they dance
 * @param {number} flourish one in how many turns is a spin
 */
export function turnOf(seed, t, amount, flourish) {
  if (!(amount > 0)) return 0;
  const every = TURN_EVERY.find((step) => amount >= step.from).beats;
  const length = amount < TURN_CALM_BELOW ? 2 * TURN_BEATS : TURN_BEATS;
  const shifted = t - (seed % every);
  const cycle = Math.floor(shifted / every);
  const into = shifted - cycle * every;
  const heading = (k) => ((mix(seed, k) % HEADINGS) / HEADINGS) * 2 * Math.PI;
  const to = heading(cycle);
  if (into >= length) return to;

  const from = heading(cycle - 1);
  const roll = mix(seed ^ 0x5bd1e995, cycle);
  const spin = roll % flourish === 0 ? (roll & 16 ? 1 : -1) * 2 * Math.PI : 0;
  return from + (to + spin - from) * ease(into / length);
}

/** No movement at all. */
export const STILL = Object.freeze({ dx: 0, dy: 0, tilt: 0, nameTurn: 0, sx: 1, sy: 1 });

/**
 * Someone's pose this frame.
 *
 * @param {number} seed a stable hash of the person
 * @param {number} beats the groove's beats
 * @param {{ kick: number, bass: number, high: number, now: number }} music
 *   kick held and fading 0-1, bass and high 0-1, now in ms
 * @param {number} amount how much they dance: 0 still, 1 fully, more for the playing song's people
 */
export function poseOf(seed, beats, { kick, bass, high, now }, amount) {
  if (!(amount > 0)) return STILL;

  const move = MOVES[seed % MOVES.length];
  const t = beats - ((seed >> 3) % 8) / 8 * LATE;
  // Half the bobbers and pogoers go on the off-beat.
  const offbeat = move !== 'sway' && move !== 'wiggle' && (seed >> 6) % 2 === 1 ? 0.5 : 0;
  // 0 on the beat, 1 between beats: a hop is up between and down on it.
  const hop = Math.abs(Math.sin(Math.PI * (t + offbeat)));
  // -1 to 1 over two beats: left on one, right on the next.
  const swing = Math.sin(Math.PI * t);
  // Louder music, bigger moves; a little even when it is quiet.
  const drive = amount * (0.5 + 0.5 * Math.min(1, bass * 1.5 + kick));

  let dx = 0;
  let dy = 0;
  let tilt = 0;
  let stretch = 0;
  if (move === 'bob') {
    dy = -BOB_LIFT * hop * drive;
    tilt = 0.2 * swing * drive;
  } else if (move === 'sway') {
    tilt = SWAY_LEAN * swing * drive;
    dx = 5 * swing * drive;
    dy = -6 * hop * drive;
  } else if (move === 'wiggle') {
    dx = WIGGLE_STEP * swing * drive;
    tilt = -0.35 * swing * drive;
  } else {
    // A pogo springs: quick off the floor, stretched at the top.
    const spring = Math.sqrt(hop);
    dy = -POGO_LIFT * spring * drive;
    stretch = 0.3 * spring * drive;
  }

  // Squashed on the kick, stretched in the air.
  const squash = SQUASH * kick * Math.min(1, amount) - stretch;
  // And bigger on it, all over.
  const pop = 1 + POP * kick * Math.min(1, amount);
  // The highs: a fast shiver, different for everyone.
  const shake = SHIVER * high * amount;
  dx += shake * Math.sin(now * 0.09 + seed);
  dy += shake * Math.sin(now * 0.11 + seed * 1.7);

  // Their heading, and their name's swing round them: each on its own beat.
  const body = turnOf(seed, t, amount, 2);
  const nameTurn = turnOf(mix(seed, 0x6e616d65), t, amount, 3);

  return { dx, dy, tilt: tilt + body, nameTurn, sx: pop * (1 + squash), sy: pop * (1 - squash) };
}
