// The beat, held long enough to see. The scene's `pulse` is 1 on a beat and
// gone within a few frames, which reads as a flicker on a wall; a look that
// should hit on the kick drum uses this instead: full on the beat, then a
// fade over `fade` seconds.

/** Seconds for a kick to fall to a third: one beat's worth at dance tempo. */
export const KICK_FADE = 0.45;

/**
 * The kick, 0-1.
 *
 * @param {number} previous last frame's kick
 * @param {number} pulse the scene's pulse, 1 on a beat
 * @param {number} dt seconds since last frame
 * @param {number} fade seconds to fall to a third
 */
export function kickLevel(previous, pulse, dt, fade = KICK_FADE) {
  return Math.min(1, Math.max(pulse, previous * Math.exp(-dt / fade)));
}
