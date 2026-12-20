// Small still pictures of the looks, for the admins' Visuals panel: each one a
// real frame of the look, drawn offscreen in the playing song's cover colours,
// so the list shows what the wall would show.
//
// Drawn one at a time and cached per cover: sixteen live canvases on a phone
// would be sixteen GPU contexts, more than some browsers allow at once.
import { AudioLevels } from './audio.js';
import { LOOKS } from './looks.js';
import { drive, swayed } from './energy.js';
import { loadCover } from './palette.js';
import { SPECTRUM_BANDS } from './renderers.js';

const WIDTH = 160;
const HEIGHT = 100;
/** Frames drawn before the picture is taken, so trails and fades settle. */
const FRAMES = 40;
const DT = 1 / 30;
const QUALITY = 0.8;

/** The cover the cached pictures were drawn for. */
let cachedCover = null;
/** @type {Map<string, Promise<string>>} look name -> data URL ('' if it cannot draw) */
let cache = new Map();
/** One preview after another; see the note at the top. */
let queue = Promise.resolve();

/**
 * A picture of a look in the colours of a cover.
 *
 * @param {string} name a look from LOOKS
 * @param {string} cover the playing song's artPath, or '' for the fallback colours
 * @param {number} [energy] the room's mood's energy (mood.js), so the still is as lively as the wall
 * @returns {Promise<string>} a data URL, or '' where the look cannot draw here
 */
export function previewFor(name, cover, energy = 0.7) {
  const key = `${cover}|${energy}`;
  if (key !== cachedCover) {
    cachedCover = key;
    cache = new Map();
  }

  if (!cache.has(name)) {
    const job = queue.then(() => draw(name, cover, energy));
    queue = job.catch(() => '');
    cache.set(name, job.catch(() => ''));
  }

  return cache.get(name);
}

/** Covers already loaded, so sixteen previews read the image once. */
const covers = new Map();

function coverOf(src) {
  if (!covers.has(src)) {
    covers.clear();
    covers.set(src, loadCover(src));
  }

  return covers.get(src);
}

async function draw(name, cover, energy) {
  const { palette, image } = await coverOf(cover);
  // Let the panel paint between pictures.
  await new Promise((resolve) => requestAnimationFrame(resolve));

  const canvas = document.createElement('canvas');
  canvas.width = WIDTH;
  canvas.height = HEIGHT;

  const renderer = LOOKS[name]?.(canvas);
  if (!renderer) return '';

  try {
    // Never started, so it plays its calm stand-in for music.
    const audio = new AudioLevels();
    const start = performance.now();
    let time = 3;
    const { pace, punch } = drive(energy);

    for (let i = 0; i < FRAMES; i++) {
      const now = start + i * DT * 1000;
      const levels = swayed(audio.levels(now, true), energy);
      time += DT * pace * (0.12 + 0.35 * levels.mid);

      renderer.draw({
        palette,
        time,
        dt: DT * pace,
        ...levels,
        pulse: levels.beat ? punch : 0,
        energy,
        spectrum: audio.spectrum(SPECTRUM_BANDS, now, true),
        waveform: renderer.waveform ? audio.waveform(renderer.waveform, now, true) : null,
        cover: image,
      });
    }

    // In the same task as the last frame, while a WebGL canvas still holds it.
    return canvas.toDataURL('image/jpeg', QUALITY);
  } finally {
    renderer.destroy();
    // destroy() frees the look's own buffers; the context itself goes here,
    // or sixteen previews would use up the browser's allowance.
    canvas.getContext('webgl')?.getExtension('WEBGL_lose_context')?.loseContext();
  }
}
