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
import { auroraRenderer } from './looks/aurora.js';
import { bokehRenderer } from './looks/bokeh.js';
import { discofloorRenderer } from './looks/discofloor.js';
import { inkRenderer } from './looks/ink.js';
import { lavaRenderer } from './looks/lava.js';
import { nightskyRenderer } from './looks/nightsky.js';
import { ripplesRenderer } from './looks/ripples.js';
import { shockwaveRenderer } from './looks/shockwave.js';
import { silkRenderer } from './looks/silk.js';
import { candlesRenderer } from './looks/candles.js';
import { fairylightsRenderer } from './looks/fairylights.js';
import { walled } from './looks/wall.js';
import { frostRenderer } from './looks/frost.js';
import { ornamentsRenderer } from './looks/ornaments.js';
import { snowfallRenderer } from './looks/snowfall.js';
import { snowflakesRenderer } from './looks/snowflakes.js';
import { treeRenderer } from './looks/tree.js';

/**
 * Each takes a canvas and returns {scale, draw(scene), destroy()} (plus
 * `waveform: n` when it wants n samples of the sound), or null where it
 * cannot run; the blobs are the fallback that always can. Every one has the
 * wall behind it (looks/wall.js: walled() for a 2D look, gl.js for a shader).
 * New looks go at the end (the Christmas ones came last), so the other moods'
 * songs keep theirs.
 */
export const LOOKS = Object.freeze({
  blobs: walled(blobRenderer),
  shader: walled(shaderRenderer),
  spectrum: walled(spectrumRenderer),
  particles: walled(particleRenderer),
  waterfall: walled(waterfallRenderer),
  ridges: walled(ridgeRenderer),
  tunnel: walled(tunnelRenderer),
  outrun: walled(outrunRenderer),
  hyperspace: walled(hyperspaceRenderer),
  flythrough: walled(flythroughRenderer),
  moire: walled(moireRenderer),
  scope: walled(scopeRenderer),
  laser: walled(laserRenderer),
  kaleidoscope: walled(kaleidoscopeRenderer),
  chladni: walled(chladniRenderer),
  julia: walled(juliaRenderer),
  newton: walled(newtonRenderer),
  aurora: walled(auroraRenderer),
  bokeh: walled(bokehRenderer),
  lava: walled(lavaRenderer),
  silk: walled(silkRenderer),
  ripples: walled(ripplesRenderer),
  ink: walled(inkRenderer),
  nightsky: walled(nightskyRenderer),
  shockwave: walled(shockwaveRenderer),
  discofloor: walled(discofloorRenderer),
  snowfall: walled(snowfallRenderer),
  fairylights: walled(fairylightsRenderer),
  tree: walled(treeRenderer),
  ornaments: walled(ornamentsRenderer),
  snowflakes: walled(snowflakesRenderer),
  frost: walled(frostRenderer),
  candles: walled(candlesRenderer),
});

/** The look names, in a fixed order. */
export const LOOK_NAMES = Object.freeze(Object.keys(LOOKS));

const CALM = ['dinner', 'lounge', 'cooldown'];
const LIVELY = ['party', 'full-energy'];
const CHRISTMAS = ['christmas'];

/**
 * The moods each look is made for (mood.js has the codes). A song's look
 * comes from its mood's looks; an admin can still pick any of them.
 */
export const LOOK_MOODS = Object.freeze({
  blobs: CALM,
  shader: CALM,
  spectrum: LIVELY,
  particles: LIVELY,
  waterfall: ['cooldown', 'party'],
  ridges: ['lounge', 'cooldown', 'full-energy'],
  tunnel: LIVELY,
  outrun: LIVELY,
  hyperspace: LIVELY,
  flythrough: ['full-energy'],
  moire: LIVELY,
  scope: ['dinner', 'cooldown'],
  laser: LIVELY,
  kaleidoscope: ['dinner', 'lounge', 'party', 'full-energy'],
  chladni: ['lounge', 'party', 'full-energy'],
  julia: [...CALM, 'full-energy'],
  newton: ['lounge', 'party', 'full-energy'],
  aurora: [...CALM, 'christmas'],
  bokeh: ['dinner', 'lounge', 'christmas'],
  lava: CALM,
  silk: [...CALM, 'christmas'],
  ripples: [...CALM, 'christmas'],
  ink: ['lounge', 'cooldown'],
  nightsky: ['dinner', 'cooldown', 'christmas'],
  shockwave: LIVELY,
  discofloor: LIVELY,
  snowfall: CHRISTMAS,
  fairylights: CHRISTMAS,
  tree: CHRISTMAS,
  ornaments: CHRISTMAS,
  snowflakes: CHRISTMAS,
  frost: CHRISTMAS,
  candles: CHRISTMAS,
});

/**
 * The looks made for a mood, in registry order; every look for no mood or
 * one this build does not know.
 *
 * @param {string | null | undefined} mood
 */
export function looksFor(mood) {
  const names = LOOK_NAMES.filter((name) => LOOK_MOODS[name]?.includes(mood));

  return names.length ? names : LOOK_NAMES;
}

/**
 * A song's look: the same key always gives the same look, so a reload keeps
 * it, and different songs spread over all the looks offered.
 *
 * @param {string} key the cover path or the title
 * @param {readonly string[]} [names] the looks to choose from
 */
export function lookFor(key, names = LOOK_NAMES) {
  let hash = 0;
  for (const char of key) hash = (hash * 31 + char.codePointAt(0)) | 0;

  return names[Math.abs(hash) % names.length];
}

/**
 * A playing track's own look in the room's mood: by its cover, else its
 * title, among the mood's looks.
 *
 * @param {{artPath?: string, title?: string} | null | undefined} track
 * @param {string | null} [mood]
 */
export function songLook(track, mood = null) {
  return lookFor(track?.artPath || track?.title || '', looksFor(mood));
}

/**
 * Which look the big screen shows. Testing on a beamer wins (?look=cycle,
 * ?look=<name>), then what an admin picked for the song playing now, then the
 * song's own in the room's mood. An admin's pick for another song, or a name
 * this build does not know, counts for nothing.
 *
 * @param {{
 *   cycling?: boolean,
 *   cycleIndex?: number,
 *   pinned?: string | null,
 *   override?: {name: string, trackId: string} | null,
 *   track?: {trackId?: string, artPath?: string, title?: string} | null,
 *   mood?: string | null,
 * }} choice
 */
export function chooseLook({
  cycling = false,
  cycleIndex = 0,
  pinned = null,
  override = null,
  track = null,
  mood = null,
}) {
  if (cycling) return LOOK_NAMES[cycleIndex % LOOK_NAMES.length];
  // 'off' draws no background, for measuring the rest of the screen.
  if (pinned === 'off') return 'off';
  if (pinned && LOOK_NAMES.includes(pinned)) return pinned;

  const picked = override && track?.trackId && override.trackId === track.trackId;
  if (picked && LOOK_NAMES.includes(override.name)) return override.name;

  return songLook(track, mood);
}
