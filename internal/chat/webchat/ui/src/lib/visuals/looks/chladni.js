// A Chladni plate: sand gathering on the still lines of a vibrating plate.
// Which pattern forms depends on where the music is loudest (low notes give
// the simple figures, high notes the intricate ones), and when it moves on
// the pattern morphs over and the sand jumps. Calm, elegant, and a quiet
// counterweight to the loud looks.
import { fragmentRenderer } from '../gl.js';
import { SHADER_SCALE } from '../renderers.js';

const SOURCE = `
void main() {
  vec2 uv = (gl_FragCoord.xy - 0.5 * resolution) / min(resolution.x, resolution.y);
  vec2 p = uv * 1.1;
  float v = cos(mode.x * PI * p.x) * cos(mode.y * PI * p.y)
          - cos(mode.y * PI * p.x) * cos(mode.x * PI * p.y);

  // The sand trembles while the plate changes its mind.
  float jitter = (noise(gl_FragCoord.xy * 0.7 + time * 40.0) - 0.5) * (0.04 + 0.25 * shake);
  float sand = 1.0 - smoothstep(0.0, 0.07 + 0.04 * bass, abs(v + jitter));
  float grain = 0.55 + 0.45 * step(0.4, hash(floor(gl_FragCoord.xy)));

  vec3 colour = c1 * 0.05
    + palette(length(uv) * 0.5 + time * 0.02) * sand * grain * (0.55 + 0.35 * bass + 0.1 * pulse);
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
/** How much louder a new region must be before the plate switches to it. */
const SWITCH_MARGIN = 1.2;
/** How quickly the pattern morphs to a new mode, per second. */
const MORPH_RATE = 0.8;
/** How quickly the sand settles after a switch, per frame. */
const SHAKE_DECAY = 0.96;

/**
 * The region of the spectrum (0 to MODES.length - 1) that is loudest. The
 * current region keeps its place unless another beats it clearly, so a
 * steady spectrum never flips back and forth.
 *
 * @param {ArrayLike<number>} spectrum 0-1 bands, low first
 * @param {number} current the region now showing
 */
export function regionFor(spectrum, current) {
  const regions = MODES.length;
  const size = spectrum.length / regions;
  const levels = Array.from({ length: regions }, (_, region) => {
    let sum = 0;
    for (let i = Math.floor(region * size); i < Math.floor((region + 1) * size); i++) sum += spectrum[i];
    return sum / size;
  });

  let best = current;
  for (let region = 0; region < regions; region++) {
    if (levels[region] > levels[best] * SWITCH_MARGIN) best = region;
  }

  return best;
}

/** The Chladni plate, or null where WebGL is unavailable. */
export function chladniRenderer(canvas) {
  let region = 0;
  let shake = 0;
  const mode = [...MODES[0]];

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: SHADER_SCALE,
    uniforms: {
      mode: {
        type: 'vec2',
        value: ({ spectrum, dt }) => {
          const next = regionFor(spectrum, region);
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
