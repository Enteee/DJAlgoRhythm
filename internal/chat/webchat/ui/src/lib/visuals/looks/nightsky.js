// A night sky: hundreds of stars turning slowly round a point above the
// screen, twinkling with the highs, and now and then a shooting star (more
// often in the livelier moods, and on a beat). A faint band of the cover's
// colours lies across it like the Milky Way. Made for Dinner and Cooldown.
import { along, ground, rgba } from '../canvas.js';

export const NIGHTSKY_SCALE = 0.75;
const STARS = 360;
/** Radians the sky turns per second of scene clock. */
const TURN = 0.01;
/** Average seconds between shooting stars in silence. */
const SHOOT_EVERY = 6;

/** The night sky, drawn on a 2D canvas. */
export function nightskyRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  const stars = Array.from({ length: STARS }, () => ({
    angle: Math.random() * Math.PI * 2,
    distance: Math.sqrt(Math.random()) * 1.3,
    size: Math.random() ** 3 * 1.6 + 0.4,
    rate: 1 + Math.random() * 4,
    phase: Math.random() * Math.PI * 2,
  }));
  /** @type {{x: number, y: number, dx: number, dy: number, life: number} | null} */
  let shooting = null;
  let turn = 0;

  return {
    scale: NIGHTSKY_SCALE,

    /** @param {import('../renderers.js').Scene} scene */
    draw({ palette, time, dt, bass, high, beat }) {
      const { width, height } = canvas;
      ground(context, width, height, palette, bass * 0.3);
      turn += dt * TURN;
      const unit = Math.min(width, height) / 600;
      const pole = [width * 0.5, -height * 0.3];
      const reach = Math.hypot(width, height);

      // The Milky Way: a faint diagonal band.
      const band = context.createLinearGradient(0, height, width, 0);
      band.addColorStop(0.3, rgba(along(palette, 0.2), 0));
      band.addColorStop(0.5, rgba(along(palette, 0.2), 0.05 + 0.03 * bass));
      band.addColorStop(0.7, rgba(along(palette, 0.2), 0));
      context.fillStyle = band;
      context.fillRect(0, 0, width, height);

      context.fillStyle = 'rgb(235,238,255)';
      for (const star of stars) {
        const angle = star.angle + turn;
        const x = pole[0] + Math.cos(angle) * star.distance * reach;
        const y = pole[1] + Math.sin(angle) * star.distance * reach;
        if (x < 0 || x > width || y < 0 || y > height) continue;
        const twinkle = 0.55 + 0.45 * Math.sin(time * star.rate * (1 + high) + star.phase);
        context.globalAlpha = Math.min(1, 0.25 + 0.5 * twinkle);
        const size = star.size * unit;
        context.fillRect(x - size / 2, y - size / 2, size, size);
      }
      context.globalAlpha = 1;

      if (!shooting && (beat || Math.random() < dt / SHOOT_EVERY)) {
        shooting = {
          x: Math.random() * width,
          y: Math.random() * height * 0.4,
          dx: (Math.random() < 0.5 ? -1 : 1) * width * 0.5,
          dy: height * 0.25,
          life: 1,
        };
      }
      if (shooting) {
        shooting.life -= dt * 1.4;
        shooting.x += shooting.dx * dt;
        shooting.y += shooting.dy * dt;
        const tail = context.createLinearGradient(
          shooting.x,
          shooting.y,
          shooting.x - shooting.dx * 0.25,
          shooting.y - shooting.dy * 0.25,
        );
        tail.addColorStop(0, rgba([255, 255, 255], 0.8 * shooting.life));
        tail.addColorStop(1, rgba(along(palette, 0.5), 0));
        context.strokeStyle = tail;
        context.lineWidth = 2 * unit;
        context.beginPath();
        context.moveTo(shooting.x, shooting.y);
        context.lineTo(shooting.x - shooting.dx * 0.25, shooting.y - shooting.dy * 0.25);
        context.stroke();
        if (shooting.life <= 0) shooting = null;
      }
    },

    destroy() {},
  };
}
