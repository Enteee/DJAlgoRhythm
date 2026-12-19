// A laser show: thin beams fanning up from below the screen through haze,
// sweeping with the mids, in the cover's colours. A kick throws the fan wide
// open, fattens and brightens the beams and strobes the haze.
import { along, ground, rgba } from '../canvas.js';
import { kickLevel } from '../kick.js';

export const LASER_SCALE = 0.75;
const BEAMS = 12;
/** The fan's width in radians, and how much a beat opens it. */
const SPREAD = 0.9;
const SPREAD_BEAT = 1.1;
/** How far the whole fan swings, quiet and busy. */
const SWEEP = 0.12;
const SWEEP_MID = 0.6;
/** Beams never swing past this far from straight up, so none points down. */
const MAX_TILT = Math.PI / 2 - 0.12;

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
    return -Math.PI / 2 + Math.max(-MAX_TILT, Math.min(MAX_TILT, swing + offset));
  });
}

/** The laser show, drawn on a 2D canvas. */
export function laserRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  let kick = 0;

  return {
    scale: LASER_SCALE,

    /** @param {import('../renderers.js').Scene} scene */
    draw({ palette, time, dt, bass, mid, pulse }) {
      const { width, height } = canvas;
      kick = kickLevel(kick, pulse, dt);
      ground(context, width, height, palette, bass * 0.4);

      const origin = [width / 2, height * 1.06];
      const length = Math.hypot(width, height) * 1.2;
      const unit = Math.min(width, height) / 600;
      context.globalCompositeOperation = 'lighter';
      context.lineCap = 'round';

      // The strobe: the haze lights up on the kick.
      if (kick > 0.02) {
        context.fillStyle = rgba(along(palette, 0.5), 0.22 * kick);
        context.fillRect(0, 0, width, height);
      }

      const fatten = 1 + 1.4 * kick;
      beamAngles(BEAMS, time, mid, kick).forEach((angle, i) => {
        const colour = along(palette, i / BEAMS);
        const end = [origin[0] + Math.cos(angle) * length, origin[1] + Math.sin(angle) * length];
        // Haze glow, then the beam, then its hot core.
        for (const [alpha, lineWidth] of [
          [0.05 + 0.1 * kick, 14],
          [0.1 + 0.15 * bass + 0.2 * kick, 4],
          [Math.min(1, 0.25 + 0.6 * bass + 0.6 * kick), 1.2],
        ]) {
          context.strokeStyle = rgba(colour, alpha);
          context.lineWidth = lineWidth * unit * fatten;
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
