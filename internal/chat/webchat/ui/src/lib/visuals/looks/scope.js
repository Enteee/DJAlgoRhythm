// An oscilloscope: the sound itself, not how loud it is. Each sample is
// plotted against the one a moment later (a phase-space Lissajous), so a pure
// tone draws an ellipse, a chord a knot, a beat a burst, all with the
// afterglow of a phosphor screen. The figure spans the whole wall, each axis
// stretched to its side. The bass grows it, and a kick blows it up, thickens
// the trace and lights the glow round it.
//
// Kept a background: the taste constellation is drawn over it, across the
// same middle of the wall. Drawn additively, with a long afterglow and full
// brightness, the figure piled up into a bright mesh there and the graph's
// names and links vanished in it; now the afterglow is short, the strokes
// are laid over each other rather than added, and even a kick stays under
// half brightness.
import { BACKGROUND, rgba } from '../canvas.js';
import { kickLevel } from '../kick.js';

export const SCOPE_SCALE = 0.75;
/** Samples per frame the scope draws. */
export const SCOPE_SAMPLES = 1024;
/** Every how many samples a point is drawn: half the strokes, the same figure. */
const STRIDE = 2;
/** How far apart the two coordinates of a point are, in samples. */
const DELAY = 48;
/** How much of the last frame survives: the phosphor's afterglow. */
const AFTERGLOW = 0.6;
/**
 * The trace's opacity: the bright line at rest and the most the music may
 * light it, and the soft glow round it likewise. Low on purpose, see above.
 */
const LINE_ALPHA = 0.22;
const LINE_ALPHA_MAX = 0.5;
const GLOW_ALPHA = 0.03;
const GLOW_ALPHA_MAX = 0.14;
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

      // Every STRIDE-th point of the figure: half the strokes, the same shape.
      const points = figurePoints(waveform, DELAY, width, height, 1 + 0.35 * bass + 0.3 * kick).filter(
        (_, i) => i % STRIDE === 0,
      );
      context.lineJoin = 'round';
      const unit = Math.min(width, height) / 600;
      trace(points, palette[1], Math.min(GLOW_ALPHA_MAX, GLOW_ALPHA + 0.06 * bass + 0.08 * kick), 6 * unit * (1 + kick));
      trace(points, palette[0], Math.min(LINE_ALPHA_MAX, LINE_ALPHA + 0.15 * bass + 0.2 * kick), 1.4 * unit * (1 + 0.6 * kick));
    },

    destroy() {},
  };
}
