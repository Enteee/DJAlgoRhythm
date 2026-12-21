// A Christmas tree of light: a garland of points spiralling down a tall cone
// that turns slowly, the far side dimmer than the near, with a few larger
// baubles and a star on top. The bass makes the star glow and the garland
// swell, the highs twinkle the baubles, and the mids turn it. It stands to one
// side so the middle of the wall stays readable. Made for Christmas.
import { ground, rgba } from '../canvas.js';

export const TREE_SCALE = 0.5;

/** Lights along the garland, and how many times it winds round the cone. */
const LIGHTS = 170;
const TURNS = 7;
const BAUBLES = 14;
/** The cone on the wall, 0-1: its axis, top, bottom and half-width at the bottom. */
const AXIS = 0.8;
const TOP = 0.1;
const BOTTOM = 0.72;
const SPREAD = 0.13;

/** A five-pointed star's path, centred on x, y. */
function starPath(context, x, y, outer) {
  const inner = outer * 0.45;
  context.beginPath();
  for (let i = 0; i < 10; i++) {
    const radius = i % 2 ? inner : outer;
    const angle = -Math.PI / 2 + (i * Math.PI) / 5;
    const px = x + Math.cos(angle) * radius;
    const py = y + Math.sin(angle) * radius;
    if (i === 0) context.moveTo(px, py);
    else context.lineTo(px, py);
  }
  context.closePath();
}

/** The tree, drawn on a 2D canvas. */
export function treeRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  const baubles = Array.from({ length: BAUBLES }, (_, i) => ({
    down: 0.15 + 0.8 * Math.random(),
    angle: Math.random() * Math.PI * 2,
    tint: i % 4,
    rate: 2 + Math.random() * 3,
    phase: Math.random() * Math.PI * 2,
  }));
  const spot = { x: 0, y: 0, near: 0 };
  let turn = 0;

  /** A soft glow fading out from its centre (a few per frame, so a gradient each is fine). */
  function halo(x, y, radius, colour, alpha) {
    const light = context.createRadialGradient(x, y, 0, x, y, radius);
    light.addColorStop(0, rgba(colour, alpha));
    light.addColorStop(1, rgba(colour, 0));
    context.fillStyle = light;
    context.beginPath();
    context.arc(x, y, radius, 0, Math.PI * 2);
    context.fill();
  }

  return {
    scale: TREE_SCALE,

    /** @param {import('../renderers.js').Scene} scene */
    draw({ palette, time, dt, bass, mid, high }) {
      const { width, height } = canvas;
      ground(context, width, height, palette, bass * 0.25);
      context.globalCompositeOperation = 'lighter';
      const unit = Math.min(width, height);
      turn += dt * (0.15 + 0.35 * mid);

      const axis = AXIS * width;
      const top = TOP * height;
      const tall = (BOTTOM - TOP) * height;
      const spread = SPREAD * width * (1 + 0.04 * bass);
      // Where a point of the cone falls on the wall, written into one reused spot.
      const place = (down, angle) => {
        spot.x = axis + Math.cos(angle) * spread * down;
        spot.y = top + down * tall + Math.sin(angle) * spread * down * 0.15;
        // 1 at the front, 0 at the back.
        spot.near = 0.5 + 0.5 * Math.sin(angle);
        return spot;
      };

      for (let i = 0; i < LIGHTS; i++) {
        const down = i / LIGHTS;
        const { x, y, near } = place(down, down * TURNS * Math.PI * 2 + turn);
        const radius = unit * (0.002 + 0.0025 * near) * (1 + 0.3 * bass);
        context.fillStyle = rgba(palette[3], 0.12 + 0.4 * near);
        context.beginPath();
        context.arc(x, y, radius, 0, Math.PI * 2);
        context.fill();
      }

      for (const bauble of baubles) {
        const { x, y, near } = place(bauble.down, bauble.angle + turn);
        const twinkle = 0.5 + 0.5 * Math.sin(time * bauble.rate * (1 + high) + bauble.phase);
        const colour = palette[bauble.tint];
        const radius = unit * (0.006 + 0.004 * near);
        halo(x, y, radius * 2.6, colour, (0.12 + 0.18 * twinkle) * (0.3 + near));
        context.fillStyle = rgba(colour, (0.3 + 0.4 * twinkle) * (0.3 + 0.7 * near));
        context.beginPath();
        context.arc(x, y, radius, 0, Math.PI * 2);
        context.fill();
      }

      // The star, glowing with the bass.
      const size = unit * 0.03 * (1 + 0.25 * bass);
      const star = top - size * 0.4;
      halo(axis, star, size * 2.6, palette[2], 0.2 + 0.3 * bass);
      context.fillStyle = rgba(palette[2], 0.55 + 0.4 * bass);
      starPath(context, axis, star, size);
      context.fill();
    },

    destroy() {},
  };
}
