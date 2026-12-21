// Fairy lights: strings of bulbs swagged across the top of the wall, each
// hanging in a soft curve between its two ends, the bulbs taking turns in the
// four colours. Every bulb listens to its own part of the spectrum, a slow
// chase runs along each string at the mood's pace, and the bass brightens
// them all a little. Made for Christmas; the lower half stays dark for the
// panels.
import { ground, rgba, slice } from '../canvas.js';

export const FAIRYLIGHTS_SCALE = 0.5;

/** The strings: where each hangs (top of the wall, 0-1) and how far it sags. */
const STRINGS = [
  { top: 0.04, sag: 0.12, bulbs: 18 },
  { top: 0.1, sag: 0.16, bulbs: 22 },
  { top: 0.02, sag: 0.24, bulbs: 26 },
  { top: 0.16, sag: 0.14, bulbs: 20 },
];
/** Bulbs per second the chase moves along a string, on the scene clock. */
const CHASE = 3;

/** The height of a string at x (0-1): a catenary-like swag between its ends. */
export function swag(string, x) {
  const t = 2 * x - 1;
  return string.top + string.sag * (1 - t * t);
}

/** The fairy lights, drawn on a 2D canvas. */
export function fairylightsRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  let chase = 0;

  return {
    scale: FAIRYLIGHTS_SCALE,

    /** @param {import('../renderers.js').Scene} scene */
    draw({ palette, time, dt, bass, spectrum }) {
      const { width, height } = canvas;
      ground(context, width, height, palette, bass * 0.25);
      const unit = Math.min(width, height);
      chase += dt * CHASE;

      STRINGS.forEach((string, row) => {
        // The wire, barely there.
        context.globalCompositeOperation = 'source-over';
        context.strokeStyle = rgba([40, 60, 45], 0.5);
        context.lineWidth = Math.max(1, unit * 0.002);
        context.beginPath();
        for (let i = 0; i <= 32; i++) {
          const x = i / 32;
          const y = swag(string, x) + 0.004 * Math.sin(time * 0.5 + row + x * 3);
          if (i === 0) context.moveTo(x * width, y * height);
          else context.lineTo(x * width, y * height);
        }
        context.stroke();

        context.globalCompositeOperation = 'lighter';
        for (let i = 0; i < string.bulbs; i++) {
          const x = (i + 0.5) / string.bulbs;
          const y = swag(string, x) + 0.004 * Math.sin(time * 0.5 + row + x * 3) + 0.012;
          const band = ((i * 7 + row * 5) % string.bulbs) / string.bulbs;
          const level = slice(spectrum, band * 0.8, band * 0.8 + 0.08);
          // The chase: a bright patch that travels along the string.
          const along = (((i - chase - row * 4) % string.bulbs) + string.bulbs) % string.bulbs;
          const lit = Math.exp(-along * 0.6);
          const glow = Math.min(1, 0.25 + 0.45 * level + 0.35 * lit + 0.2 * bass);
          const colour = palette[(i + row) % palette.length];
          const radius = unit * 0.006;

          // Halo, then the bulb.
          context.fillStyle = rgba(colour, 0.06 + 0.12 * glow);
          context.beginPath();
          context.arc(x * width, y * height, radius * (3 + 2 * glow), 0, Math.PI * 2);
          context.fill();
          context.fillStyle = rgba(colour, 0.35 + 0.55 * glow);
          context.beginPath();
          context.arc(x * width, y * height, radius, 0, Math.PI * 2);
          context.fill();
        }
      });
    },

    destroy() {},
  };
}
