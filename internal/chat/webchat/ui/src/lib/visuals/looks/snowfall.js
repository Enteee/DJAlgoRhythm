// Snowfall: three layers of flakes drifting down past each other, the far
// ones small and slow, the near ones large and soft as if out of focus. The
// mids are the wind that sways them, a rise in the bass sends a gust that
// swirls the near layer, and the highs make single flakes glint gold. Made
// for Christmas: calm, no beat needed.
import { ground, rgba } from '../canvas.js';

export const SNOWFALL_SCALE = 0.5;

/** The layers, far to near: how many flakes, how big, how fast they fall. */
const LAYERS = [
  { count: 140, size: 0.0025, fall: 0.035, soft: false },
  { count: 70, size: 0.005, fall: 0.06, soft: false },
  { count: 22, size: 0.014, fall: 0.1, soft: true },
];
/** How fast a gust dies down, per second. */
const GUST_DECAY = 1.6;
/** A rise of the bass above its running average this large sets off a gust. */
const GUST_RISE = 0.12;
/** How fast the running average of the bass follows it, per second. */
const AVERAGE_RATE = 2;

function scatter() {
  return LAYERS.map((layer, depth) => ({
    ...layer,
    depth,
    flakes: Array.from({ length: layer.count }, () => ({
      x: Math.random(),
      y: Math.random(),
      phase: Math.random() * Math.PI * 2,
      wobble: 0.5 + Math.random(),
      glint: Math.random(),
    })),
  }));
}

/** The snowfall, drawn on a 2D canvas. */
export function snowfallRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  const layers = scatter();
  let average = 0;
  let gust = 0;
  let wind = 0;

  return {
    scale: SNOWFALL_SCALE,

    /** @param {import('../renderers.js').Scene} scene */
    draw({ palette, time, dt, bass, mid, high }) {
      const { width, height } = canvas;
      ground(context, width, height, palette, bass * 0.3);
      context.globalCompositeOperation = 'lighter';
      const unit = Math.min(width, height);

      average += (bass - average) * Math.min(1, dt * AVERAGE_RATE);
      if (bass - average > GUST_RISE) gust = Math.min(1, gust + (bass - average));
      gust = Math.max(0, gust - dt * GUST_DECAY);
      // The wind turns slowly, stronger with busier music.
      wind = Math.sin(time * 0.4) * (0.01 + 0.03 * mid);

      for (const layer of layers) {
        const near = layer.depth / (layers.length - 1);
        const colour = palette[3];
        for (const flake of layer.flakes) {
          const swirl = gust * near * Math.sin(time * 3 + flake.phase) * 0.08;
          flake.y += layer.fall * dt * (1 + 0.5 * gust * near);
          flake.x += (wind * (0.4 + near) + swirl) * dt * 4;
          if (flake.y > 1.05) {
            flake.y -= 1.1;
            flake.x = Math.random();
          }
          flake.x = ((flake.x % 1) + 1) % 1;

          const x = (flake.x + 0.01 * Math.sin(time * flake.wobble + flake.phase)) * width;
          const y = flake.y * height;
          const radius = layer.size * unit;
          // A glint: now and then a flake catches the light with the highs.
          const glints = flake.glint > 0.93 ? high * (0.5 + 0.5 * Math.sin(time * 5 + flake.phase)) : 0;
          const tint = glints > 0.2 ? palette[2] : colour;
          // Thinner toward the bottom, where the panels sit.
          const fade = 1 - 0.6 * Math.max(0, flake.y - 0.55) / 0.45;
          const alpha = (0.18 + 0.25 * (1 - near) + 0.5 * glints) * fade;

          context.fillStyle = rgba(tint, layer.soft ? alpha * 0.35 : alpha);
          context.beginPath();
          context.arc(x, y, layer.soft ? radius * 1.8 : radius, 0, Math.PI * 2);
          context.fill();
          if (layer.soft) {
            // Out of focus: a dim disc with a brighter core.
            context.fillStyle = rgba(tint, alpha * 0.5);
            context.beginPath();
            context.arc(x, y, radius, 0, Math.PI * 2);
            context.fill();
          }
        }
      }
    },

    destroy() {},
  };
}
