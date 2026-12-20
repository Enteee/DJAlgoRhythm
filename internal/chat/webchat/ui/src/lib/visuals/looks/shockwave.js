// Shockwaves: every kick bursts a ring from the centre that races out to the
// edges, up to four at once, and at full energy the whole wall flashes with
// it. Between kicks a slow ring breathes with the bass. Made for Party and
// Full Energy.
import { fragmentRenderer } from '../gl.js';
import { kickLevel } from '../kick.js';
import { SHADER_SCALE } from '../renderers.js';

/** How fast a ring races out, in screen heights per second. */
const SPEED = 1.1;
/** A ring is gone once it is this old, in seconds. */
const LIFE = 1.6;

const SOURCE = `
float wave(float r, float age, float a) {
  if (age > ${LIFE.toFixed(2)}) return 0.0;
  float front = age * ${SPEED.toFixed(2)};
  float width = 0.02 + 0.05 * age;
  float jag = 1.0 + 0.08 * sin(a * 9.0 + age * 20.0);
  return exp(-abs(r - front * jag) / width) * (1.0 - age / ${LIFE.toFixed(2)});
}

void main() {
  vec2 uv = (gl_FragCoord.xy - 0.5 * resolution) / resolution.y;
  float r = length(uv);
  float a = atan(uv.y, uv.x);
  float rings = wave(r, ages.x, a) + wave(r, ages.y, a + 1.0) + wave(r, ages.z, a + 2.0) + wave(r, ages.w, a + 3.0);
  float breath = exp(-abs(r - 0.18 - 0.12 * bass) * 30.0) * (0.15 + 0.3 * bass);
  vec3 colour = palette(r * 0.6 - time * 0.05) * (rings * 0.8 + breath);
  vec3 flash = c1 * 0.12 * kick * kick * exp(-r * 1.5);
  gl_FragColor = vec4(vec3(0.012, 0.012, 0.018) + colour + flash, 1.0);
}
`;

/** The shockwaves, or null where WebGL is unavailable. */
export function shockwaveRenderer(canvas) {
  let kick = 0;
  // The ages of the four newest rings, oldest replaced first.
  const ages = [9, 9, 9, 9];
  let next = 0;

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: SHADER_SCALE,
    uniforms: {
      ages: {
        type: 'vec4',
        value: ({ dt, beat }) => {
          for (let i = 0; i < ages.length; i++) ages[i] += dt;
          if (beat) {
            ages[next] = 0;
            next = (next + 1) % ages.length;
          }
          return ages;
        },
      },
      kick: { type: 'float', value: ({ pulse, dt }) => (kick = kickLevel(kick, pulse, dt)) },
    },
  });
}
