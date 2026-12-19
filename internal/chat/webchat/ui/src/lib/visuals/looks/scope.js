// An oscilloscope: the sound itself, not how loud it is. Each sample is
// plotted against the one a moment later (a phase-space Lissajous), so a pure
// tone draws an ellipse, a chord a knot, a beat a burst, all with the
// afterglow of a phosphor screen.
import { BACKGROUND, rgba } from '../canvas.js';

export const SCOPE_SCALE = 0.75;
/** Samples per frame the scope draws. */
export const SCOPE_SAMPLES = 1024;
/** How far apart the two coordinates of a point are, in samples. */
const DELAY = 48;
/** How much of the last frame survives: the phosphor's afterglow. */
const AFTERGLOW = 0.82;

/**
 * The points of the figure: sample i against sample i + delay, scaled to a
 * square in the middle of the screen. Silence is the centre.
 *
 * @param {ArrayLike<number>} samples -1..1
 * @param {number} delay in samples
 * @param {number} width
 * @param {number} height
 * @returns {Array<[number, number]>}
 */
export function figurePoints(samples, delay, width, height) {
  const size = Math.min(width, height) * 0.42;
  const points = [];
  for (let i = 0; i + delay < samples.length; i++) {
    points.push([width / 2 + samples[i] * size, height / 2 - samples[i + delay] * size]);
  }
  return points;
}

/** The oscilloscope, drawn on a 2D canvas. */
export function scopeRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  let first = true;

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
    draw({ palette, waveform, bass, pulse }) {
      const { width, height } = canvas;
      context.globalCompositeOperation = 'source-over';
      context.fillStyle = rgba(BACKGROUND, first ? 1 : 1 - AFTERGLOW);
      context.fillRect(0, 0, width, height);
      first = false;

      const points = figurePoints(waveform, DELAY, width, height);
      context.globalCompositeOperation = 'lighter';
      context.lineJoin = 'round';
      const unit = Math.min(width, height) / 600;
      trace(points, palette[1], 0.08 + 0.06 * bass, 9 * unit);
      trace(points, palette[0], 0.45 + 0.3 * bass + 0.15 * pulse, 1.6 * unit);
    },

    destroy() {},
  };
}
