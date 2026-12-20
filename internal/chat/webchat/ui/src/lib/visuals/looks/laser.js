// A laser show: thin beams fanning up from below the screen through haze,
// sweeping with the mids, in the cover's colours. A kick throws the fan wide
// open, fattens and brightens the beams and strobes the haze.
import { along, ground, rgba } from '../canvas.js';
import { kickLevel } from '../kick.js';
import { surge } from '../energy.js';

export const LASER_SCALE = 0.75;
const BEAMS = 12;
/** Beams at full energy, per fan. */
const BEAMS_WILD = 20;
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
export function beamAngles(count, time, mid, pulse, wild = 0) {
  // At full energy the fan sweeps several times as fast and as wide.
  const swing = Math.sin(time * (0.6 + 2.4 * wild)) * (SWEEP + SWEEP_MID * mid) * (1 + 0.6 * wild);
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
    draw({ palette, time, dt, bass, mid, pulse, energy }) {
      const { width, height } = canvas;
      const wild = surge(energy);
      kick = kickLevel(kick, pulse, dt);
      ground(context, width, height, palette, bass * 0.4);

      const length = Math.hypot(width, height) * 1.2;
      const unit = Math.min(width, height) / 600;
      context.globalCompositeOperation = 'lighter';
      context.lineCap = 'round';

      // The strobe: the haze lights up on the kick, much harder at full energy.
      if (kick > 0.02) {
        context.fillStyle = rgba(along(palette, 0.5 + 0.5 * wild * kick), (0.22 + 0.33 * wild) * kick);
        context.fillRect(0, 0, width, height);
      }

      const fatten = 1 + (1.4 + 1.2 * wild) * kick;
      const count = Math.round(BEAMS + (BEAMS_WILD - BEAMS) * wild);
      // At full energy a second fan comes down from the top, crossing the first.
      const fans = [{ origin: [width / 2, height * 1.06], way: 1, strength: 1 }];
      if (wild > 0.05) fans.push({ origin: [width / 2, -height * 0.06], way: -1, strength: wild });

      for (const { origin, way, strength } of fans) {
        beamAngles(count, time + (way < 0 ? 1.7 : 0), mid, kick, wild).forEach((angle, i) => {
          const colour = along(palette, i / count + (way < 0 ? 0.5 : 0));
          const end = [origin[0] + Math.cos(angle) * length, origin[1] + Math.sin(angle) * length * way];
          // Haze glow, then the beam, then its hot core.
          for (const [alpha, lineWidth] of [
            [0.05 + 0.1 * kick, 14],
            [0.1 + 0.15 * bass + 0.2 * kick, 4],
            [Math.min(1, 0.25 + 0.6 * bass + 0.6 * kick), 1.2],
          ]) {
            context.strokeStyle = rgba(colour, alpha * strength);
            context.lineWidth = lineWidth * unit * fatten;
            context.beginPath();
            context.moveTo(...origin);
            context.lineTo(...end);
            context.stroke();
          }
        });
      }
    },

    destroy() {},
  };
}
