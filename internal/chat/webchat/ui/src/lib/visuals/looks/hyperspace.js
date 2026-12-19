// Hyperspace: stars streaming out of the middle at you. The bass sets the
// speed, a beat throws everything into warp so the stars stretch into
// streaks, and the highs make them twinkle.
import { along, ground, rgba } from '../canvas.js';

/** Stars are thin lines; three quarters of the pixels keep them crisp. */
export const HYPERSPACE_SCALE = 0.75;
const STARS = 420;
/** Closest a star comes before it starts again far away. */
const NEAREST = 0.02;
/** Depth per second: cruising, the bass on top, a beat's warp on top of that. */
const CRUISE = 0.12;
const RUSH = 0.6;
const WARP = 1.6;
/** How much longer than their step the streaks are drawn during warp. */
const STREAK = 6;

/**
 * A star somewhere in the box in front of the screen, at a depth.
 *
 * @param {() => number} random 0-1
 * @param {number} z depth, 1 is farthest
 */
export function newStar(random, z = random()) {
  return { x: random() * 2 - 1, y: random() * 2 - 1, z: Math.max(NEAREST, z), colour: random() };
}

/**
 * Moves every star `distance` closer, sending those that passed the screen
 * back to the far end with new positions.
 */
export function stepStars(stars, distance, random) {
  for (let i = 0; i < stars.length; i++) {
    stars[i].z -= distance;
    if (stars[i].z <= NEAREST) stars[i] = newStar(random, 1);
  }
}

/** Where a star lands on a width × height screen, perspective from the middle. */
export function project(star, z, width, height) {
  const focal = Math.min(width, height) * 0.5;
  return [width / 2 + (star.x / z) * focal, height / 2 + (star.y / z) * focal];
}

/** Hyperspace, drawn on a 2D canvas. */
export function hyperspaceRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  const stars = Array.from({ length: STARS }, () => newStar(Math.random));

  return {
    scale: HYPERSPACE_SCALE,

    /** @param {import('../renderers.js').Scene} scene */
    draw({ palette, dt, bass, high, pulse }) {
      const { width, height } = canvas;
      ground(context, width, height, palette, bass * 0.5);

      const distance = dt * (CRUISE + RUSH * bass + WARP * pulse);
      stepStars(stars, distance, Math.random);

      context.globalCompositeOperation = 'lighter';
      context.lineCap = 'round';
      const tail = distance * (1 + STREAK * pulse) + 0.004;

      for (const star of stars) {
        const [x, y] = project(star, star.z, width, height);
        const [tx, ty] = project(star, star.z + tail, width, height);
        const near = 1 - star.z;
        const twinkle = 1 - high * 0.5 * Math.random();
        context.strokeStyle = rgba(along(palette, star.colour), (0.25 + 0.6 * near) * twinkle);
        context.lineWidth = 0.6 + 2.2 * near * near;
        context.beginPath();
        context.moveTo(tx, ty);
        context.lineTo(x, y);
        context.stroke();
      }
    },

    destroy() {},
  };
}
