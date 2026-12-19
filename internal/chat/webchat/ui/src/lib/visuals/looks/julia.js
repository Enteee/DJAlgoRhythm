// A Julia set that the music bends: its constant circles slowly through the
// shapes the classic family offers (dendrites, spirals, dust), the mids push
// it along, the bass swells it and a kick punches in and jolts it on. It
// breathes in and out rather than diving,
// since a deep zoom runs out of float precision on any GPU.
import { fragmentRenderer } from '../gl.js';
import { kickLevel } from '../kick.js';
import { SHADER_SCALE } from '../renderers.js';

const ITERATIONS = 96;

const SOURCE = `
void main() {
  vec2 uv = (gl_FragCoord.xy - 0.5 * resolution) / min(resolution.x, resolution.y);
  float zoom = 1.2 + 0.3 * sin(time * 0.05) + 0.45 * kick;
  float turn = time * 0.02;
  vec2 z = mat2(cos(turn), -sin(turn), sin(turn), cos(turn)) * uv * 2.6 / zoom;

  float n = 0.0;
  bool escaped = false;
  for (int i = 0; i < ${ITERATIONS}; i++) {
    z = vec2(z.x * z.x - z.y * z.y, 2.0 * z.x * z.y) + seed;
    if (dot(z, z) > 64.0) {
      escaped = true;
      break;
    }
    n += 1.0;
  }

  vec3 colour = c3 * 0.05;
  if (escaped) {
    // The smooth iteration count, so the bands blend instead of stepping.
    float t = (n - log2(log2(dot(z, z))) + 4.0) / ${ITERATIONS}.0;
    // A faint glow where points escape at once, brightening towards the set.
    colour = palette(t * 3.0 + time * 0.02) * (0.12 + 0.88 * pow(clamp(t, 0.0, 1.0), 0.5));
  }
  gl_FragColor = vec4(colour * (0.3 + 0.85 * bass + 1.0 * kick), 1.0);
}
`;

/** The classic family c = 0.7885·e^(ia): connected, filigree sets throughout. */
const RADIUS = 0.7885;
/** How far the bass swells the constant outwards. */
const SWELL = 0.06;
/** How fast the constant circles (radians per second), quiet and busy. */
const ORBIT = 0.03;
const ORBIT_MID = 0.4;
/** How far a full kick jolts the constant on, radians per second. */
const JOLT = 1.2;

/**
 * The Julia constant at an angle on the family's circle, swollen by the bass.
 *
 * @param {number} angle radians
 * @param {number} bass 0-1
 * @returns {[number, number]}
 */
export function seedAt(angle, bass) {
  const radius = RADIUS + SWELL * bass;
  return [radius * Math.cos(angle), radius * Math.sin(angle)];
}

/** The Julia set, or null where WebGL is unavailable. */
export function juliaRenderer(canvas) {
  let angle = Math.random() * 2 * Math.PI;
  let kick = 0;

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: SHADER_SCALE,
    uniforms: {
      kick: { type: 'float', value: ({ pulse, dt }) => (kick = kickLevel(kick, pulse, dt)) },
      seed: {
        type: 'vec2',
        value: ({ dt, mid, bass }) => {
          angle += dt * (ORBIT + ORBIT_MID * mid + JOLT * kick);
          return seedAt(angle, bass);
        },
      },
    },
  });
}
