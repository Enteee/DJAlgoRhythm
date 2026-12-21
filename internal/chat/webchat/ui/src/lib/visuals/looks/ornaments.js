// Ornaments: glass baubles hanging from the top of the wall on threads of
// different lengths, each a shaded sphere with a highlight and a cap. They
// swing like pendulums that slowly come to rest; a rise in the bass nudges
// them on (no beat needed, which a calm mood lets through anyway), and the
// highs flick their highlights. Made for Christmas.
import { ground, rgba } from '../canvas.js';

export const ORNAMENTS_SCALE = 0.5;
export const BAUBLES = 8;
/** How fast a swing dies down, per second. */
export const DAMPING = 0.35;
/** A rise of the bass above its running average this large nudges them. */
export const NUDGE_RISE = 0.1;
/** At most one nudge this often, in seconds. */
export const NUDGE_COOLDOWN = 0.4;
/** How fast the running average of the bass follows it, per second. */
const AVERAGE_RATE = 2;
/** Gravity over thread length, so a long thread swings slower. */
const GRAVITY = 2.2;

/**
 * The swinging, apart from the drawing so it can be tested: each frame swings
 * every bauble and, on a rise in the bass, nudges them.
 */
export function pendulums(count = BAUBLES) {
  const lengths = Array.from({ length: count }, (_, i) => 0.18 + 0.32 * (((i * 5) % count) / count));
  const angles = Array.from({ length: count }, () => (Math.random() - 0.5) * 0.2);
  const speeds = new Array(count).fill(0);
  let average = 0;
  let cooldown = 0;

  return {
    lengths,
    angles,
    speeds,

    /** @param {{dt: number, bass: number}} levels */
    step({ dt, bass }) {
      average += (bass - average) * Math.min(1, dt * AVERAGE_RATE);
      cooldown = Math.max(0, cooldown - dt);
      const rise = bass - average;
      const nudged = rise > NUDGE_RISE && cooldown === 0;
      if (nudged) cooldown = NUDGE_COOLDOWN;

      for (let i = 0; i < count; i++) {
        const pull = (-GRAVITY / lengths[i]) * Math.sin(angles[i]);
        speeds[i] += (pull - DAMPING * speeds[i]) * dt;
        if (nudged) speeds[i] += (i % 2 ? 1 : -1) * rise * 1.5;
        angles[i] += speeds[i] * dt;
      }

      return nudged;
    },
  };
}

/** The ornaments, drawn on a 2D canvas. */
export function ornamentsRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  const swing = pendulums();

  return {
    scale: ORNAMENTS_SCALE,

    /** @param {import('../renderers.js').Scene} scene */
    draw({ palette, time, dt, bass, high }) {
      const { width, height } = canvas;
      ground(context, width, height, palette, bass * 0.25);
      swing.step({ dt, bass });
      const unit = Math.min(width, height);

      for (let i = 0; i < BAUBLES; i++) {
        const hook = ((i + 0.5) / BAUBLES) * width;
        const thread = swing.lengths[i] * height;
        const angle = swing.angles[i];
        const x = hook + Math.sin(angle) * thread;
        const y = Math.cos(angle) * thread;
        const radius = unit * (0.035 + 0.012 * (i % 3));
        const colour = palette[i % palette.length];

        context.globalCompositeOperation = 'source-over';
        context.strokeStyle = rgba(palette[2], 0.35);
        context.lineWidth = Math.max(1, unit * 0.0015);
        context.beginPath();
        context.moveTo(hook, 0);
        context.lineTo(x, y - radius);
        context.stroke();

        // The cap.
        context.fillStyle = rgba(palette[2], 0.55);
        context.fillRect(x - radius * 0.2, y - radius * 1.12, radius * 0.4, radius * 0.18);

        // The glass: dark at the rim, the colour toward the light.
        const body = context.createRadialGradient(
          x - radius * 0.35,
          y - radius * 0.35,
          radius * 0.1,
          x,
          y,
          radius,
        );
        body.addColorStop(0, rgba(colour, 0.75));
        body.addColorStop(0.7, rgba(colour, 0.4));
        body.addColorStop(1, rgba(colour, 0.12));
        context.fillStyle = body;
        context.beginPath();
        context.arc(x, y, radius, 0, Math.PI * 2);
        context.fill();

        // The highlight, flicking with the highs.
        context.globalCompositeOperation = 'lighter';
        const flick = 0.25 + 0.4 * high * (0.5 + 0.5 * Math.sin(time * 4 + i));
        context.fillStyle = rgba(palette[3], flick);
        context.beginPath();
        context.arc(x - radius * 0.4, y - radius * 0.4, radius * 0.16, 0, Math.PI * 2);
        context.fill();
      }
    },

    destroy() {},
  };
}
