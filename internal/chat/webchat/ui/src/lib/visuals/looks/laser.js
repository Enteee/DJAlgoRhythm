// A laser show: thin beams fanning up from below the screen through haze,
// sweeping with the mids and fanning out on a beat, in the cover's colours.
import { along, ground, rgba } from '../canvas.js';

export const LASER_SCALE = 0.75;
const BEAMS = 12;
/** The fan's width in radians, and how much a beat opens it. */
const SPREAD = 0.9;
const SPREAD_BEAT = 0.55;
/** How far the whole fan swings, quiet and busy. */
const SWEEP = 0.12;
const SWEEP_MID = 0.35;

/**
 * Each beam's angle (radians, -π/2 straight up): an even fan, swung as a
 * whole by the mids, opened by a beat, each beam wavering a little on its own.
 *
 * @param {number} count
 * @param {number} time scene clock
 * @param {number} mid 0-1
 * @param {number} pulse 0-1
 */
export function beamAngles(count, time, mid, pulse) {
  const swing = Math.sin(time * 0.6) * (SWEEP + SWEEP_MID * mid);
  const spread = SPREAD + SPREAD_BEAT * pulse;
  return Array.from({ length: count }, (_, i) => {
    const offset = (i / (count - 1) - 0.5) * spread * (1 + 0.15 * Math.sin(time * 0.37 + i));
    return -Math.PI / 2 + swing + offset;
  });
}

/** The laser show, drawn on a 2D canvas. */
export function laserRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  return {
    scale: LASER_SCALE,

    /** @param {import('../renderers.js').Scene} scene */
    draw({ palette, time, bass, mid, pulse }) {
      const { width, height } = canvas;
      ground(context, width, height, palette, bass * 0.4);

      const origin = [width / 2, height * 1.06];
      const length = Math.hypot(width, height) * 1.2;
      const unit = Math.min(width, height) / 600;
      context.globalCompositeOperation = 'lighter';
      context.lineCap = 'round';

      beamAngles(BEAMS, time, mid, pulse).forEach((angle, i) => {
        const colour = along(palette, i / BEAMS);
        const end = [origin[0] + Math.cos(angle) * length, origin[1] + Math.sin(angle) * length];
        // Haze glow, then the beam, then its hot core.
        for (const [alpha, lineWidth] of [
          [0.05, 14],
          [0.12, 4],
          [0.35 + 0.4 * bass + 0.15 * pulse, 1.2],
        ]) {
          context.strokeStyle = rgba(colour, alpha);
          context.lineWidth = lineWidth * unit;
          context.beginPath();
          context.moveTo(...origin);
          context.lineTo(...end);
          context.stroke();
        }
      });
    },

    destroy() {},
  };
}
