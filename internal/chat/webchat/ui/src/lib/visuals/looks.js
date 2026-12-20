// Every look the big screen's background can take, by name. The one place a
// look is registered: Background.svelte draws from it and Screen.svelte picks
// a song's look from its names, so the two cannot disagree.
import {
  blobRenderer,
  particleRenderer,
  ridgeRenderer,
  shaderRenderer,
  spectrumRenderer,
  waterfallRenderer,
} from './renderers.js';
import { chladniRenderer } from './looks/chladni.js';
import { flythroughRenderer } from './looks/flythrough.js';
import { hyperspaceRenderer } from './looks/hyperspace.js';
import { juliaRenderer } from './looks/julia.js';
import { kaleidoscopeRenderer } from './looks/kaleidoscope.js';
import { laserRenderer } from './looks/laser.js';
import { moireRenderer } from './looks/moire.js';
import { newtonRenderer } from './looks/newton.js';
import { outrunRenderer } from './looks/outrun.js';
import { scopeRenderer } from './looks/scope.js';
import { tunnelRenderer } from './looks/tunnel.js';

/**
 * Each takes a canvas and returns {scale, draw(scene), destroy()} (plus
 * `waveform: n` when it wants n samples of the sound), or null where it
 * cannot run; the blobs are the fallback that always can.
 */
export const LOOKS = Object.freeze({
  blobs: blobRenderer,
  shader: shaderRenderer,
  spectrum: spectrumRenderer,
  particles: particleRenderer,
  waterfall: waterfallRenderer,
  ridges: ridgeRenderer,
  tunnel: tunnelRenderer,
  outrun: outrunRenderer,
  hyperspace: hyperspaceRenderer,
  flythrough: flythroughRenderer,
  moire: moireRenderer,
  scope: scopeRenderer,
  laser: laserRenderer,
  kaleidoscope: kaleidoscopeRenderer,
  chladni: chladniRenderer,
  julia: juliaRenderer,
  newton: newtonRenderer,
});

/** The look names, in a fixed order. */
export const LOOK_NAMES = Object.freeze(Object.keys(LOOKS));

/**
 * A song's look: the same key always gives the same look, so a reload keeps
 * it, and different songs spread over all of them.
 *
 * @param {string} key the cover path or the title
 */
export function lookFor(key) {
  let hash = 0;
  for (const char of key) hash = (hash * 31 + char.codePointAt(0)) | 0;

  return LOOK_NAMES[Math.abs(hash) % LOOK_NAMES.length];
}

/**
 * A playing track's own look: by its cover, else its title.
 *
 * @param {{artPath?: string, title?: string} | null | undefined} track
 */
export function songLook(track) {
  return lookFor(track?.artPath || track?.title || '');
}

/**
 * Which look the big screen shows. Testing on a beamer wins (?look=cycle,
 * ?look=<name>), then what an admin picked for the song playing now, then the
 * song's own. An admin's pick for another song, or a name this build does not
 * know, counts for nothing.
 *
 * @param {{
 *   cycling?: boolean,
 *   cycleIndex?: number,
 *   pinned?: string | null,
 *   override?: {name: string, trackId: string} | null,
 *   track?: {trackId?: string, artPath?: string, title?: string} | null,
 * }} choice
 */
export function chooseLook({ cycling = false, cycleIndex = 0, pinned = null, override = null, track = null }) {
  if (cycling) return LOOK_NAMES[cycleIndex % LOOK_NAMES.length];
  // 'off' draws no background, for measuring the rest of the screen.
  if (pinned === 'off') return 'off';
  if (pinned && LOOK_NAMES.includes(pinned)) return pinned;

  const picked = override && track?.trackId && override.trackId === track.trackId;
  if (picked && LOOK_NAMES.includes(override.name)) return override.name;

  return songLook(track);
}
