// Silk: long ribbons of light flowing across the wall in slow waves, each a
// fan of fine threads in one of the cover's colours. The mids make them flow,
// the bass lifts their swell; in the livelier moods a kick snaps a ripple
// down them.
import { along, ground, rgba } from '../canvas.js';
import { kickLevel } from '../kick.js';

export const SILK_SCALE = 0.5;
const RIBBONS = 4;
const THREADS = 6;
const POINTS = 48;

/** The silk, drawn on a 2D canvas. */
export function silkRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  let kick = 0;

  return {
    scale: SILK_SCALE,

    /** @param {import('../renderers.js').Scene} scene */
    draw({ palette, time, dt, bass, mid, pulse }) {
      const { width, height } = canvas;
      kick = kickLevel(kick, pulse, dt);
      ground(context, width, height, palette, bass * 0.4);
      context.globalCompositeOperation = 'lighter';
      context.lineWidth = Math.max(1, Math.min(width, height) / 320);

      for (let r = 0; r < RIBBONS; r++) {
        const colour = along(palette, r / RIBBONS);
        const centre = height * (0.25 + (0.5 * r) / (RIBBONS - 1));
        const swell = height * (0.08 + 0.05 * bass + 0.04 * kick);

        for (let t = 0; t < THREADS; t++) {
          const spread = (t / (THREADS - 1) - 0.5) * height * 0.06;
          context.strokeStyle = rgba(colour, 0.12 + 0.1 * mid + 0.12 * kick);
          context.beginPath();
          for (let p = 0; p <= POINTS; p++) {
            const u = p / POINTS;
            const wave =
              Math.sin(u * 5 + time * (0.5 + 0.1 * r) + r * 1.3) +
              0.5 * Math.sin(u * 11 - time * 0.7 + t * 0.15) +
              kick * 0.6 * Math.sin(u * 30 - time * 8);
            const y = centre + wave * swell + spread * (1 + 0.5 * Math.sin(u * 3 + time * 0.4));
            if (p === 0) context.moveTo(0, y);
            else context.lineTo(u * width, y);
          }
          context.stroke();
        }
      }
    },

    destroy() {},
  };
}
