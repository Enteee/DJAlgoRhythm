// How lively the wall is: the room's mood gives an energy from 0 (a dinner)
// to 1 (full energy), and drive() turns it into the few multipliers every
// look already answers to, applied once in Background.svelte rather than in
// each look:
//   pace   scales the scene clock and dt, so every look's cruise, rush and
//          spin go slower or faster;
//   punch  scales the beat pulse, so a kick lurches, flashes and bursts less
//          or more, and below BEAT_FLOOR a beat no longer counts at all;
//   sway   scales the bass, mid and high levels the looks swell and brighten
//          with, so a quiet mood stays calm even when the music is loud;
//   glow   is the background's overall brightness.

/** Below this punch a beat no longer bursts or warps anything. */
export const BEAT_FLOOR = 0.25;

/** How long the wall takes to settle into a new mood, in seconds. */
export const ENERGY_EASE_SECONDS = 3;

/**
 * How far past a party the room is: 0 up to Party's energy, rising to 1 at
 * Full Energy. A look uses it for what only the wildest mood should get, on
 * top of what drive() already does for every mood.
 *
 * @param {number | undefined} energy
 */
export function surge(energy = 0) {
  const t = Math.min(1, Math.max(0, (energy - SURGE_FROM) / (1 - SURGE_FROM)));

  return t * t * (3 - 2 * t);
}

/** The energy above which surge() starts: Party's (mood.js). */
export const SURGE_FROM = 0.7;

/**
 * The multipliers for an energy between 0 and 1.
 *
 * @param {number} energy
 * @returns {{ pace: number, punch: number, sway: number, glow: number }}
 */
export function drive(energy) {
  const e = Math.min(1, Math.max(0, energy));

  return {
    pace: 0.4 + 0.95 * e,
    punch: e ** 1.3,
    sway: 0.4 + 0.6 * e,
    glow: 0.7 + 0.3 * e,
  };
}

/**
 * Moves the energy toward its target over about ENERGY_EASE_SECONDS, so a
 * change of mood is a drift and not a jump.
 *
 * @param {number} current
 * @param {number} target
 * @param {number} dt seconds since the last frame
 */
export function easeEnergy(current, target, dt) {
  const step = Math.min(1, dt / ENERGY_EASE_SECONDS) * 3;

  return current + (target - current) * Math.min(1, step);
}

/**
 * A scene's levels as the mood lets them through: the raw audio levels and
 * beat, with the pulse already kept by the caller.
 *
 * @param {{bass: number, mid: number, high: number, beat: boolean}} levels
 * @param {number} energy
 */
export function swayed(levels, energy) {
  const { sway, punch } = drive(energy);

  return {
    bass: levels.bass * sway,
    mid: levels.mid * sway,
    high: levels.high * sway,
    beat: levels.beat && punch >= BEAT_FLOOR,
  };
}
