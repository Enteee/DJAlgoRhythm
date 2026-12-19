// The song's own cover, folded through a mirror into a turning mandala, so
// every song's kaleidoscope is made of its artwork. The mids turn it, the
// bass zooms it, a kick punches in and whips it round, and busier passages
// get more mirror segments. Without a
// cover, palette-coloured smoke is folded instead.
import { fragmentRenderer } from '../gl.js';
import { kickLevel } from '../kick.js';
import { SHADER_SCALE } from '../renderers.js';

const SOURCE = `
void main() {
  vec2 uv = (gl_FragCoord.xy - 0.5 * resolution) / min(resolution.x, resolution.y);
  float r = length(uv);
  float wedge = TAU / segments;
  float a = mod(atan(uv.y, uv.x) + spin, wedge);
  a = abs(a - 0.5 * wedge);
  vec2 q = vec2(cos(a), sin(a)) * r * (1.0 - 0.5 * bass - 0.3 * kick);
  q += vec2(0.5) + 0.18 * vec2(sin(time * 0.11), cos(time * 0.07));

  // Ping-pong into 0..1, so the artwork mirrors at its edges, never tears.
  vec2 t = abs(mod(q, 2.0) - 1.0);
  vec3 art = hasCover > 0.5 ? texture2D(cover, t).rgb : palette(fbm(q * 3.0 + time * 0.05));

  float vignette = 1.0 - smoothstep(0.35, 1.15, r);
  gl_FragColor = vec4(art * (0.22 + 0.6 * bass + 0.8 * kick) * vignette, 1.0);
}
`;

/** How fast it turns (radians per second), quiet and busy. */
const SPIN = 0.04;
const SPIN_MID = 0.8;
/** Extra turn at a full kick, radians per second: the whip. */
const SPIN_KICK = 2.5;
/** How slowly the segment count follows the music: a passage, not a bar. */
const SECTION_RATE = 0.015;

/**
 * Mirror segments for a long-run mid level: 6, 8, 10 or 12, always even so
 * the mirror closes cleanly.
 *
 * @param {number} mids 0-1
 */
export function segmentsFor(mids) {
  return 6 + 2 * Math.round(Math.min(1, Math.max(0, mids)) * 3);
}

/** The cover kaleidoscope, or null where WebGL is unavailable. */
export function kaleidoscopeRenderer(canvas) {
  let spin = 0;
  let section = 0.3;
  let kick = 0;

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: SHADER_SCALE,
    cover: true,
    uniforms: {
      kick: { type: 'float', value: ({ pulse, dt }) => (kick = kickLevel(kick, pulse, dt)) },
      spin: { type: 'float', value: ({ dt, mid }) => (spin += dt * (SPIN + SPIN_MID * mid + SPIN_KICK * kick)) },
      segments: {
        type: 'float',
        value: ({ mid }) => {
          section += (mid - section) * SECTION_RATE;
          return segmentsFor(section);
        },
      },
    },
  });
}
