// Bokeh: soft, out-of-focus discs of light drifting slowly, like candles and
// fairy lights seen past a dinner table. Each listens to its own part of the
// spectrum and glows with it; the bass swells them all a little. Made for
// Dinner and Lounge: dim, warm and slow.
import { along, ground, rgba, slice } from '../canvas.js';

export const BOKEH_SCALE = 0.5;
const DISCS = 26;

/** The discs' paths: where each starts, how big, how fast it drifts. */
function scatter() {
  return Array.from({ length: DISCS }, (_, i) => ({
    x: Math.random(),
    y: Math.random(),
    size: 0.04 + Math.random() * 0.09,
    drift: 0.01 + Math.random() * 0.025,
    phase: Math.random() * Math.PI * 2,
    band: i / DISCS,
    tint: Math.random(),
  }));
}

/** The bokeh, drawn on a 2D canvas. */
export function bokehRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  const discs = scatter();

  return {
    scale: BOKEH_SCALE,

    /** @param {import('../renderers.js').Scene} scene */
    draw({ palette, time, dt, bass, spectrum }) {
      const { width, height } = canvas;
      ground(context, width, height, palette, bass * 0.5);
      context.globalCompositeOperation = 'lighter';
      const unit = Math.min(width, height);

      for (const disc of discs) {
        // Upward drift, swaying sideways, wrapping round the top.
        disc.y -= disc.drift * dt;
        if (disc.y < -0.15) disc.y += 1.3;
        const x = (disc.x + 0.04 * Math.sin(time * 0.3 + disc.phase)) * width;
        const y = disc.y * height;
        const level = slice(spectrum, disc.band * 0.8, disc.band * 0.8 + 0.1);
        const radius = disc.size * unit * (1 + 0.25 * bass + 0.2 * level);
        const colour = along(palette, disc.tint);
        const alpha = Math.min(0.5, 0.08 + 0.22 * level + 0.05 * bass);

        const light = context.createRadialGradient(x, y, radius * 0.55, x, y, radius);
        light.addColorStop(0, rgba(colour, alpha));
        light.addColorStop(0.85, rgba(colour, alpha * 0.8));
        light.addColorStop(1, rgba(colour, 0));
        context.fillStyle = light;
        context.beginPath();
        context.arc(x, y, radius, 0, Math.PI * 2);
        context.fill();
      }
    },

    destroy() {},
  };
}
