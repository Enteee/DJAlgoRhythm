// A Newton fractal: every point on the wall runs Newton's method towards one
// of the three cube roots of one, and is coloured by which root it reaches
// and how long it took. The basins of the three roots meet in endlessly
// braided borders. It is meant to hit hard: the bass lengthens the steps (the
// relaxation), so the braids bloom and tangle; the mids push every step (the
// "nova" variant) and turn the pattern, so it writhes; a kick punches the
// zoom in, bursts the braids, jolts the turn and throws the colours round.
import { fragmentRenderer } from '../gl.js';
import { kickLevel } from '../kick.js';
import { SHADER_SCALE } from '../renderers.js';

const ITERATIONS = 40;

const SOURCE = `
vec2 mul(vec2 a, vec2 b) {
  return vec2(a.x * b.x - a.y * b.y, a.x * b.y + a.y * b.x);
}

vec2 divide(vec2 a, vec2 b) {
  return vec2(a.x * b.x + a.y * b.y, a.y * b.x - a.x * b.y) / max(dot(b, b), 1e-9);
}

void main() {
  vec2 uv = (gl_FragCoord.xy - 0.5 * resolution) / min(resolution.x, resolution.y);
  // A kick punches deep in; the turn is driven from outside (mids and kicks).
  float zoom = 1.0 + 0.25 * sin(time * 0.04) + 1.1 * kick;
  vec2 z = mat2(cos(spin), -sin(spin), sin(spin), cos(spin)) * uv * 2.4 / zoom;

  // The three roots of z^3 = 1.
  vec2 r0 = vec2(1.0, 0.0);
  vec2 r1 = vec2(-0.5, 0.8660254);
  vec2 r2 = vec2(-0.5, -0.8660254);

  float steps = 0.0;
  float root = -1.0;
  float closeness = 0.0;
  for (int i = 0; i < ${ITERATIONS}; i++) {
    vec2 z2 = mul(z, z);
    vec2 f = mul(z2, z) - vec2(1.0, 0.0);
    vec2 slope = 3.0 * z2;
    vec2 move = relax * divide(f, slope) + nova;
    z -= move;

    // Settled when it stops moving, not when it reaches a root: the nova push
    // moves where the points come to rest, away from the roots themselves.
    float stride = length(move);
    if (stride < 0.002) {
      float d0 = length(z - r0);
      float d1 = length(z - r1);
      float d2 = length(z - r2);
      float nearest = min(d0, min(d1, d2));
      root = d0 == nearest ? 0.0 : (d1 == nearest ? 1.0 : 2.0);
      closeness = stride;
      break;
    }
    steps += 1.0;
  }

  // A point that never settled (the overshoot on a heavy bass does that) is
  // tinted by where it wandered to, dimly, rather than left a black hole.
  vec3 colour = palette(atan(z.y, z.x) / TAU + time * 0.02) * 0.14;
  if (root >= 0.0) {
    // Fractional steps from how close the last one landed, so the bands
    // shade smoothly; quick convergence is bright, the braids glow darker.
    float t = (steps + log2(0.002 / max(closeness, 1e-7)) * 0.3) / ${ITERATIONS}.0;
    // Each kick throws the basins' colours round the palette.
    vec3 basin = palette(root / 3.0 + 0.08 * sin(time * 0.05) + 0.3 * kick);
    colour = basin * (0.25 + 0.75 * exp(-5.0 * t)) + palette(t * 2.0 + time * 0.02) * 0.25 * t;
  }
  gl_FragColor = vec4(colour * (0.3 + 0.85 * bass + 1.0 * kick), 1.0);
}
`;

/** Plain Newton steps; the bass lengthens them up to RELAX_BASS more. */
const RELAX = 1.0;
const RELAX_BASS = 0.7;
/** How far a full kick overshoots on top: the braids burst on the beat. */
const RELAX_KICK = 0.55;
/** How quickly the relaxation follows the music, per frame: fast, so it hits. */
const RELAX_RATE = 0.3;
/** How far the mids push every step, and how fast that push turns. */
const NOVA = 0.09;
const NOVA_TURN = 0.15;
const NOVA_TURN_MID = 1.2;
/** How fast the whole pattern turns: drifting, faster with the mids, a jolt per kick. */
const SPIN = 0.02;
const SPIN_MID = 0.35;
const SPIN_KICK = 2.5;

/**
 * The relaxation for a bass level: 1 is plain Newton's method, larger
 * overshoots and grows the braids.
 *
 * @param {number} bass 0-1
 */
export function relaxationFor(bass) {
  return RELAX + RELAX_BASS * Math.min(1, Math.max(0, bass));
}

/**
 * The nova push: a small constant at an angle, its length set by the mids.
 *
 * @param {number} angle radians
 * @param {number} mid 0-1
 * @returns {[number, number]}
 */
export function novaAt(angle, mid) {
  const length = NOVA * Math.min(1, Math.max(0, mid));
  return [length * Math.cos(angle), length * Math.sin(angle)];
}

/** The Newton fractal, or null where WebGL is unavailable. */
export function newtonRenderer(canvas) {
  let relax = RELAX;
  let angle = Math.random() * 2 * Math.PI;
  let spin = 0;
  let kick = 0;

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: SHADER_SCALE,
    uniforms: {
      kick: { type: 'float', value: ({ pulse, dt }) => (kick = kickLevel(kick, pulse, dt)) },
      relax: {
        type: 'float',
        value: ({ bass }) => (relax += (relaxationFor(bass) + RELAX_KICK * kick - relax) * RELAX_RATE),
      },
      spin: {
        type: 'float',
        value: ({ dt, mid }) => (spin += dt * (SPIN + SPIN_MID * mid + SPIN_KICK * kick)),
      },
      nova: {
        type: 'vec2',
        value: ({ dt, mid }) => {
          angle += dt * (NOVA_TURN + NOVA_TURN_MID * mid);
          return novaAt(angle, mid);
        },
      },
    },
  });
}
