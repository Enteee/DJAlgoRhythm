// The wall behind every look: four soft fields of light, one in each of the
// playing song's palette colours, drifting slowly across the wall on their
// own paths (on the scene clock, so at the mood's pace) and swelling a little
// with the bass. A new song's colours cross-fade in with its palette.
//
// It only lifts what a look leaves dark: each pixel is the brighter of the
// look and the wall ('lighten' on a 2D canvas, max() in the shaders, gl.js),
// so whatever a look draws stays as it was. And it stays dark: every field is
// held under WALL_MAX_LUMA however pale the cover, and where fields overlap
// the brighter wins rather than adding up, so nowhere is the wall brighter
// than that. The looks, and the guests' drawings, names and links drawn over
// the wall, still stand out.
import { rgba } from '../canvas.js';

/** The most of a palette colour a field shows, 0-1. */
export const WALL_SHARE = 0.42;
/** The brightest a field's middle may be, as relative luminance (0-1). */
export const WALL_MAX_LUMA = 0.16;
/** What the wall shows between the fields: the palette's mean, this dim. */
export const WALL_BASE = 0.4;
/** How much the bass swells the fields. */
export const WALL_SWELL = 0.18;

/**
 * Each field's path: its centre wanders round the wall on two slow sines
 * (frequencies on the scene clock, phases), and its size in wall heights.
 */
export const WALL_FIELDS = Object.freeze([
  Object.freeze({ fx: 0.31, fy: 0.23, px: 0.0, py: 1.3, size: 0.55 }),
  Object.freeze({ fx: 0.19, fy: 0.29, px: 2.1, py: 4.0, size: 0.5 }),
  Object.freeze({ fx: 0.25, fy: 0.17, px: 4.2, py: 0.4, size: 0.42 }),
  Object.freeze({ fx: 0.14, fy: 0.21, px: 5.5, py: 2.6, size: 0.36 }),
]);

/** The pixels of the small canvas the 2D wall is painted on, in height. */
const WALL_PIXELS = 54;

/** A colour at a share of its brightness, as a new triple (a few per frame). */
function dim([r, g, b], share) {
  return [r * share, g * share, b * share];
}

/** Relative luminance of an RGB colour in 0-255, 0-1. */
export function luma([r, g, b]) {
  return (0.2126 * r + 0.7152 * g + 0.0722 * b) / 255;
}

/**
 * A palette colour as the wall shows it, written into `out`: a share of it,
 * darkened further if that would be brighter than WALL_MAX_LUMA.
 */
export function wallTone(colour, out) {
  const share = Math.min(WALL_SHARE, WALL_MAX_LUMA / Math.max(luma(colour), 1e-3));
  for (let c = 0; c < 3; c++) out[c] = colour[c] * share;

  return out;
}

/** Where a field's centre is at a time, 0-1 across and down, written into `out`. */
export function fieldCentre(field, time, out) {
  out[0] = 0.5 + 0.42 * Math.sin(time * field.fx + field.px);
  out[1] = 0.5 + 0.38 * Math.sin(time * field.fy + field.py);

  return out;
}

/**
 * Paints the wall over a whole (small) 2D context: the dim mean, then each
 * field over it where it is the brighter.
 */
export function paintWall(context, width, height, palette, time, bass, share = 1) {
  const tone = [0, 0, 0];
  for (let c = 0; c < 3; c++) tone[c] = palette.reduce((sum, colour) => sum + colour[c], 0) / palette.length;
  wallTone(tone, tone);
  for (let c = 0; c < 3; c++) tone[c] *= WALL_BASE * share;

  // Opaque, so laying it with 'lighten' is the same max() as in the shaders.
  context.globalCompositeOperation = 'source-over';
  context.fillStyle = rgba(tone, 1);
  context.fillRect(0, 0, width, height);
  context.globalCompositeOperation = 'lighten';

  const centre = [0, 0];
  WALL_FIELDS.forEach((field, i) => {
    wallTone(palette[i % palette.length], tone);
    fieldCentre(field, time, centre);
    const x = centre[0] * width;
    const y = centre[1] * height;
    // A Gaussian, in stops: exp(-(2t)^2) out to twice the size.
    const radius = 2 * field.size * height * (1 + WALL_SWELL * bass);
    const light = context.createRadialGradient(x, y, 0, x, y, radius);
    // Opaque from the middle out to black, so 'lighten' is a max(), as in GLSL.
    for (const t of [0, 0.25, 0.5, 0.75, 1]) light.addColorStop(t, rgba(dim(tone, share * Math.exp(-4 * t * t)), 1));
    context.fillStyle = light;
    context.fillRect(0, 0, width, height);
  });
  context.globalCompositeOperation = 'source-over';
}

/** The wall in GLSL, for gl.js: wall(uv) with uv 0-1 and y up, from c0-c3. */
export const WALL_GLSL = `
vec3 wallTone(vec3 c) {
  float l = dot(c, vec3(0.2126, 0.7152, 0.0722));
  return c * min(${WALL_SHARE.toFixed(3)}, ${WALL_MAX_LUMA.toFixed(3)} / max(l, 0.001));
}

float wallField(vec2 p, float wide, float fx, float fy, float px, float py, float size) {
  vec2 centre = vec2((0.5 + 0.42 * sin(time * fx + px)) * wide, 1.0 - (0.5 + 0.38 * sin(time * fy + py)));
  float reach = size * (1.0 + ${WALL_SWELL.toFixed(3)} * bass);
  vec2 d = (p - centre) / reach;
  return exp(-dot(d, d));
}

vec3 wall(vec2 uv) {
  float wide = resolution.x / resolution.y;
  vec2 p = vec2(uv.x * wide, uv.y);
  vec3 colour = wallTone((c0 + c1 + c2 + c3) * 0.25) * ${WALL_BASE.toFixed(3)};
${WALL_FIELDS.map(
  ({ fx, fy, px, py, size }, i) =>
    `  colour = max(colour, wallTone(c${i}) * wallField(p, wide, ${fx.toFixed(3)}, ${fy.toFixed(3)}, ${px.toFixed(3)}, ${py.toFixed(3)}, ${size.toFixed(3)}));`,
).join('\n')}
  return colour;
}
`;

/**
 * A 2D look with the wall behind it: after each frame, the wall is laid over
 * with 'lighten', so it shows only where the look is darker. A shader look
 * is passed through as it is: gl.js lays its wall. `wall` on the look (0-1)
 * dims it for a look that wants a darker one.
 *
 * @param {(canvas: HTMLCanvasElement) => object | null} make a look's factory
 */
export function walled(make) {
  return (canvas) => {
    const inner = make(canvas);
    if (!inner) return null;

    // The same context the look took, or null where it took WebGL.
    const context = canvas.getContext?.('2d');
    const doc = canvas.ownerDocument ?? globalThis.document;
    const small = context && doc ? doc.createElement('canvas') : null;
    const smallContext = small?.getContext('2d');
    if (!smallContext) return inner;

    return {
      ...inner,

      /** @param {import('../renderers.js').Scene} scene */
      draw(scene) {
        inner.draw(scene);
        const { width, height } = canvas;
        // As few pixels as the wall needs, at the canvas's own shape: it is all soft.
        const wide = Math.max(1, Math.round((WALL_PIXELS * width) / Math.max(1, height)));
        if (small.width !== wide) small.width = wide;
        if (small.height !== WALL_PIXELS) small.height = WALL_PIXELS;
        paintWall(smallContext, wide, WALL_PIXELS, scene.palette, scene.time, scene.bass, inner.wall ?? 1);

        context.globalCompositeOperation = 'lighten';
        context.globalAlpha = 1;
        context.imageSmoothingEnabled = true;
        context.drawImage(small, 0, 0, width, height);
        context.globalCompositeOperation = 'source-over';
      },

      destroy() {
        inner.destroy();
      },
    };
  };
}
