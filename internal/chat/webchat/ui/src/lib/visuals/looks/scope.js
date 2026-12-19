// An oscilloscope: the sound itself, not how loud it is. Each sample is
// plotted against the one a moment later (a phase-space Lissajous), so a pure
// tone draws an ellipse, a chord a knot, a beat a burst, all with the
// afterglow of a phosphor screen. The figure spans the whole wall, each axis
// stretched to its side. The bass grows it, and a kick blows it up, thickens
// the trace and lights the glow round it.
import { BACKGROUND, rgba } from '../canvas.js';
import { kickLevel } from '../kick.js';

export const SCOPE_SCALE = 0.75;
/** Samples per frame the scope draws. */
export const SCOPE_SAMPLES = 1024;
/** How far apart the two coordinates of a point are, in samples. */
const DELAY = 48;
/** How much of the last frame survives: the phosphor's afterglow. */
const AFTERGLOW = 0.82;
/**
 * The figure's reach from the middle, as a share of each side of the screen
 * (0.5 touches the edge), at rest and the most the music may grow it.
 */
const SIZE = 0.4;
const MAX_SIZE = 0.49;

/**
 * The points of the figure: sample i against sample i + delay, the first
 * across the width and the second up the height, so the figure fills the
 * screen whatever its shape; grown by `gain` but never off it. Silence is the
 * centre.
 *
 * @param {ArrayLike<number>} samples -1..1
 * @param {number} delay in samples
 * @param {number} width
 * @param {number} height
 * @param {number} gain 1 is the resting size
 * @returns {Array<[number, number]>}
 */
export function figurePoints(samples, delay, width, height, gain = 1) {
  const reach = Math.min(MAX_SIZE, SIZE * gain);
  const across = width * reach;
  const up = height * reach;
  const points = [];
  for (let i = 0; i + delay < samples.length; i++) {
    points.push([width / 2 + samples[i] * across, height / 2 - samples[i + delay] * up]);
  }
  return points;
}

/** The oscilloscope, drawn on a 2D canvas. */
export function scopeRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  let first = true;
  let kick = 0;

  /** One pass of the figure at a width and opacity. */
  function trace(points, colour, alpha, width) {
    context.strokeStyle = rgba(colour, alpha);
    context.lineWidth = width;
    context.beginPath();
    points.forEach(([x, y], i) => (i === 0 ? context.moveTo(x, y) : context.lineTo(x, y)));
    context.stroke();
  }

  return {
    scale: SCOPE_SCALE,
    waveform: SCOPE_SAMPLES,

    /** @param {import('../renderers.js').Scene} scene */
    draw({ palette, waveform, dt, bass, pulse }) {
      const { width, height } = canvas;
      kick = kickLevel(kick, pulse, dt);
      context.globalCompositeOperation = 'source-over';
      context.fillStyle = rgba(BACKGROUND, first ? 1 : 1 - AFTERGLOW);
      context.fillRect(0, 0, width, height);
      first = false;

      const points = figurePoints(waveform, DELAY, width, height, 1 + 0.35 * bass + 0.3 * kick);
      context.globalCompositeOperation = 'lighter';
      context.lineJoin = 'round';
      const unit = Math.min(width, height) / 600;
      trace(points, palette[1], 0.06 + 0.2 * bass + 0.3 * kick, 9 * unit * (1 + 1.5 * kick));
      trace(points, palette[0], Math.min(1, 0.35 + 0.5 * bass + 0.5 * kick), 1.6 * unit * (1 + kick));
    },

    destroy() {},
  };
}
