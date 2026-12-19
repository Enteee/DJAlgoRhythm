// The big screen's colours, taken from the current cover.
//
// Covers are proxied same-origin (art.go), so a canvas can read them without
// tainting. The work is a coarse histogram, not k-means: 32×32 pixels into
// 4-bit-per-channel buckets is a few thousand additions, and the result only
// has to look like the cover from across a room.

/** How many colours the background is painted with. */
export const PALETTE_SIZE = 4;

/** Side of the square the cover is shrunk to before counting. */
const SAMPLE_SIZE = 32;

/** Bits kept per channel when bucketing; 4 gives 4096 buckets. */
const BUCKET_BITS = 4;

/** Darker than this, or lighter, a pixel says nothing about the cover's hue. */
const MIN_LIGHTNESS = 0.12;
const MAX_LIGHTNESS = 0.92;

/** Two picks closer than this (RGB distance, 0–441) count as the same colour. */
const MIN_DISTANCE = 60;

/** The app's own accent family, for covers with no usable colour at all. */
export const FALLBACK_PALETTE = [
  [29, 185, 84],
  [20, 110, 160],
  [120, 60, 170],
  [200, 70, 120],
];

/** Lightness and saturation of an RGB colour, both 0–1 (HSL). */
function lightSat([r, g, b]) {
  const max = Math.max(r, g, b) / 255;
  const min = Math.min(r, g, b) / 255;
  const lightness = (max + min) / 2;
  const chroma = max - min;
  const saturation = chroma === 0 ? 0 : chroma / (1 - Math.abs(2 * lightness - 1));

  return { lightness, saturation };
}

function distance(a, b) {
  return Math.hypot(a[0] - b[0], a[1] - b[1], a[2] - b[2]);
}

/**
 * Picks PALETTE_SIZE colours from RGBA pixel data, most characteristic first.
 *
 * A bucket's score is how many pixels fell into it times how saturated their
 * average is, so a small vivid area beats a large grey one: on a dark wall the
 * grey would only look like smoke. Always returns exactly PALETTE_SIZE colours;
 * a cover with too few distinct ones is topped up from the fallback.
 *
 * @param {ArrayLike<number>} pixels RGBA, as in ImageData.data
 * @returns {number[][]} [[r, g, b], ...]
 */
export function paletteFrom(pixels) {
  const shift = 8 - BUCKET_BITS;
  /** @type {Map<number, {n: number, r: number, g: number, b: number}>} */
  const buckets = new Map();

  for (let i = 0; i + 3 < pixels.length; i += 4) {
    // Mostly transparent pixels are not part of the picture.
    if (pixels[i + 3] < 128) continue;

    const r = pixels[i];
    const g = pixels[i + 1];
    const b = pixels[i + 2];
    const key = ((r >> shift) << (2 * BUCKET_BITS)) | ((g >> shift) << BUCKET_BITS) | (b >> shift);
    const bucket = buckets.get(key) ?? { n: 0, r: 0, g: 0, b: 0 };

    bucket.n += 1;
    bucket.r += r;
    bucket.g += g;
    bucket.b += b;
    buckets.set(key, bucket);
  }

  const candidates = [];

  for (const bucket of buckets.values()) {
    const colour = [bucket.r, bucket.g, bucket.b].map((sum) => Math.round(sum / bucket.n));
    const { lightness, saturation } = lightSat(colour);

    if (lightness < MIN_LIGHTNESS || lightness > MAX_LIGHTNESS) continue;

    // A floor on saturation's weight, so a muted cover still yields its own
    // colours rather than the fallback.
    candidates.push({ colour, score: bucket.n * (0.05 + saturation) });
  }

  // Ties broken by the colour itself, so the same cover always gives the same
  // palette regardless of Map iteration order.
  candidates.sort((a, b) => b.score - a.score || a.colour.join().localeCompare(b.colour.join()));

  const picked = [];

  for (const { colour } of candidates) {
    if (picked.every((other) => distance(other, colour) >= MIN_DISTANCE)) {
      picked.push(colour);
    }
    if (picked.length === PALETTE_SIZE) break;
  }

  for (const colour of FALLBACK_PALETTE) {
    if (picked.length === PALETTE_SIZE) break;
    picked.push(colour);
  }

  return picked;
}

/** What loadCover gives back when there is no usable cover. */
export const NO_COVER = Object.freeze({ palette: FALLBACK_PALETTE, image: null });

/**
 * Loads a cover and returns its palette and the image itself (for looks that
 * draw the artwork), or the fallback palette and no image when there is no
 * cover or it cannot be read.
 *
 * @param {string} src same-origin image URL
 * @returns {Promise<{palette: number[][], image: HTMLImageElement | null}>}
 */
export function loadCover(src) {
  if (!src) return Promise.resolve(NO_COVER);

  return new Promise((resolve) => {
    const image = new Image();

    image.onload = () => {
      try {
        const canvas = document.createElement('canvas');
        canvas.width = SAMPLE_SIZE;
        canvas.height = SAMPLE_SIZE;

        const context = canvas.getContext('2d', { willReadFrequently: true });
        context.drawImage(image, 0, 0, SAMPLE_SIZE, SAMPLE_SIZE);
        resolve({ palette: paletteFrom(context.getImageData(0, 0, SAMPLE_SIZE, SAMPLE_SIZE).data), image });
      } catch {
        resolve(NO_COVER);
      }
    };
    image.onerror = () => resolve(NO_COVER);
    image.src = src;
  });
}
