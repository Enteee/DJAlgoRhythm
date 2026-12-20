// A Chladni plate: sand gathering on the still lines of a vibrating plate.
// Which pattern forms follows what the music is doing: each part of the
// spectrum is heard against its own recent level, and the part that just got
// louder than usual takes the plate (low notes give the simple figures, high
// notes the intricate ones). Changes like to land on a beat, never come
// faster than MIN_HOLD and never wait longer than MAX_HOLD; the pattern morphs
// over and the sand jumps. Every kick throws the sand up
// and flares the lines; the bass thickens and brightens them.
import { fragmentRenderer } from '../gl.js';
import { kickLevel } from '../kick.js';
import { SHADER_SCALE } from '../renderers.js';
import { surge } from '../energy.js';

const SOURCE = `
void main() {
  vec2 uv = (gl_FragCoord.xy - 0.5 * resolution) / min(resolution.x, resolution.y);
  vec2 p = uv * 1.1;
  float v = cos(mode.x * PI * p.x) * cos(mode.y * PI * p.y)
          - cos(mode.y * PI * p.x) * cos(mode.x * PI * p.y);

  // The sand trembles while the plate changes its mind.
  // At full energy (wild) the sand jumps higher and the lines run thicker.
  float jitter = (noise(gl_FragCoord.xy * 0.7 + time * 40.0) - 0.5)
               * (0.04 + 0.25 * shake + (0.4 + 0.5 * wild) * kick);
  float sand = 1.0 - smoothstep(0.0, 0.05 + (0.12 + 0.08 * wild) * bass + (0.07 + 0.08 * wild) * kick, abs(v + jitter));
  float grain = 0.55 + 0.45 * step(0.4, hash(floor(gl_FragCoord.xy)));

  vec3 colour = c1 * 0.05
    + palette(length(uv) * 0.5 + time * (0.02 + 0.25 * wild))
      * sand * grain * (0.3 + 0.85 * bass + (1.0 + 1.2 * wild) * kick);
  // A ring of light runs out from the middle on every kick.
  colour += c2 * wild * kick * 0.25 * exp(-abs(length(uv) - (1.0 - kick) * 0.9) * 12.0);
  colour *= 1.0 - 0.6 * smoothstep(0.55, 1.25, length(uv));
  gl_FragColor = vec4(colour, 1.0);
}
`;

/** Plate modes (n, m), simplest first: one per region of the spectrum. */
export const MODES = [
  [1, 2],
  [1, 3],
  [2, 3],
  [1, 4],
  [2, 5],
  [3, 4],
  [3, 5],
  [4, 5],
];
/** How quickly the pattern morphs to a new mode, per second. */
const MORPH_RATE = 2.2;
/** How quickly the sand settles after a switch, per frame. */
const SHAKE_DECAY = 0.96;
/** Seconds of music a region's usual level is taken over. */
const USUAL_SECONDS = 4;
/** How much more excited than the showing region another must be to take over. */
const SWITCH_MARGIN = 1.15;
/** On a beat a smaller lead is enough: changes like to land on the rhythm. */
const BEAT_MARGIN = 1.02;
/** Seconds a pattern stays at least, and at most. */
export const MIN_HOLD = 1.2;
export const MAX_HOLD = 8;
/** A region quieter than this counts as this, so silence never looks exciting. */
const FLOOR = 0.03;

/** A fresh plate: showing the simplest figure, nothing heard yet. */
export function plateState() {
  return { region: 0, held: 0, usual: new Array(MODES.length).fill(0) };
}

/**
 * Advances the plate by one frame and returns the region (0 to MODES.length - 1)
 * it now shows. Each region's level is heard against its own usual level, so
 * the region that just rose wins rather than the one that is always loudest.
 *
 * @param {{region: number, held: number, usual: number[]}} state from plateState, updated in place
 * @param {ArrayLike<number>} spectrum 0-1 bands, low first
 * @param {number} dt seconds since last frame
 * @param {boolean} beat whether this frame is a beat
 * @param {boolean} [eager] whether any beat may change the figure (full energy)
 */
export function advancePlate(state, spectrum, dt, beat, eager = false) {
  const regions = MODES.length;
  const size = spectrum.length / regions;
  const blend = Math.min(1, dt / USUAL_SECONDS);
  const excitement = new Array(regions);

  for (let region = 0; region < regions; region++) {
    let sum = 0;
    for (let i = Math.floor(region * size); i < Math.floor((region + 1) * size); i++) sum += spectrum[i];
    const level = sum / size;
    excitement[region] = Math.max(level, FLOOR) / Math.max(state.usual[region], FLOOR);
    state.usual[region] += (level - state.usual[region]) * blend;
  }

  state.held += dt;
  if (state.held < MIN_HOLD) return state.region;

  let best = state.region === 0 ? 1 : 0;
  for (let region = 0; region < regions; region++) {
    if (region !== state.region && excitement[region] > excitement[best]) best = region;
  }

  const margin = beat ? BEAT_MARGIN : SWITCH_MARGIN;
  const changes = excitement[best] > excitement[state.region] * margin || (eager && beat);
  if (changes || state.held >= MAX_HOLD) {
    state.region = best;
    state.held = 0;
  }

  return state.region;
}

/** The Chladni plate, or null where WebGL is unavailable. */
export function chladniRenderer(canvas) {
  const plate = plateState();
  let region = 0;
  let shake = 0;
  let kick = 0;
  const mode = [...MODES[0]];

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: SHADER_SCALE,
    uniforms: {
      kick: { type: 'float', value: ({ pulse, dt }) => (kick = kickLevel(kick, pulse, dt)) },
      wild: { type: 'float', value: ({ energy }) => surge(energy) },
      mode: {
        type: 'vec2',
        value: ({ spectrum, dt, beat, energy }) => {
          // The beat itself (the pulse is scaled by the mood); at full energy
          // any beat may change the figure.
          const next = advancePlate(plate, spectrum, dt, beat, surge(energy) > 0.5);
          if (next !== region) {
            region = next;
            shake = 1;
          }
          const target = MODES[region];
          const step = Math.min(1, dt * MORPH_RATE);
          mode[0] += (target[0] - mode[0]) * step;
          mode[1] += (target[1] - mode[1]) * step;
          return mode;
        },
      },
      shake: { type: 'float', value: () => (shake *= SHAKE_DECAY) },
    },
  });
}
