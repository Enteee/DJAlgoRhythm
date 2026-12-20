// Shockwaves: every hit of the bass bursts a ring from the centre that races
// out past the corners, up to eight at once, as bright and as thick as the hit
// was hard. Behind them the whole wall is concentric bands lit by the
// spectrum, the bass in the middle and the highs at the edges, so it moves
// with the music between the hits too. Made for Party and Full Energy.
import { fragmentRenderer } from '../gl.js';
import { kickLevel } from '../kick.js';
import { SHADER_SCALE } from '../renderers.js';

/** How fast a ring races out, in screen heights per second. */
export const SPEED = 1.5;
/** A ring is gone once it is this old, in seconds: past the corners by then. */
export const LIFE = 1.3;
/** How many rings can be out at once. */
export const RINGS = 8;
/**
 * A hit: the bass this much above its running average, and loud enough to
 * matter, at most this often. Far more sensitive than the scene's beat, which
 * this also takes.
 */
export const HIT_RATIO = 1.15;
export const HIT_FLOOR = 0.12;
export const HIT_COOLDOWN = 0.11;
/** How fast the running average of the bass follows it, per second. */
const AVERAGE_RATE = 3;

const SOURCE = `
float wave(float r, float age, float strength, float a) {
  if (age > ${LIFE.toFixed(2)} || strength <= 0.0) return 0.0;
  float front = age * ${SPEED.toFixed(2)};
  float width = (0.015 + 0.05 * strength) * (1.0 + 1.5 * age);
  float jag = 1.0 + 0.05 * sin(a * 7.0 + age * 18.0);
  float fade = 1.0 - age / ${LIFE.toFixed(2)};
  return exp(-abs(r - front * jag) / width) * fade * (0.5 + strength);
}

void main() {
  vec2 uv = (gl_FragCoord.xy - 0.5 * resolution) / resolution.y;
  float r = length(uv);
  float a = atan(uv.y, uv.x);

  float rings = wave(r, agesA.x, powerA.x, a) + wave(r, agesA.y, powerA.y, a + 1.0)
              + wave(r, agesA.z, powerA.z, a + 2.0) + wave(r, agesA.w, powerA.w, a + 3.0)
              + wave(r, agesB.x, powerB.x, a + 4.0) + wave(r, agesB.y, powerB.y, a + 5.0)
              + wave(r, agesB.z, powerB.z, a + 6.0) + wave(r, agesB.w, powerB.w, a + 7.0);

  // The wall behind: bands spreading slowly outwards, each lit by its part
  // of the spectrum, bass in the middle, highs out at the corners.
  float band = clamp(r / 1.05, 0.0, 1.0);
  float level = texture2D(spectrum, vec2(band, 0.5)).r;
  float bands = pow(0.5 + 0.5 * cos((r - time * 0.25) * 34.0), 3.0);
  float field = (0.1 + 0.8 * level) * (0.3 + 0.7 * bands);

  vec3 colour = palette(r * 0.55 - time * 0.05) * (rings + field * (0.55 + 0.7 * bass));
  vec3 flash = c1 * 0.14 * kick * kick * exp(-r * 1.2);
  gl_FragColor = vec4(vec3(0.012, 0.012, 0.018) + colour + flash, 1.0);
}
`;

/**
 * The hit detector and the rings it sets off, apart from the drawing so it
 * can be tested: each frame ages the rings and starts a new one on a hit.
 */
export function shockwaves() {
  const ages = new Array(RINGS).fill(LIFE + 1);
  const power = new Array(RINGS).fill(0);
  let next = 0;
  let average = 0;
  let cooldown = 0;

  return {
    ages,
    power,

    /** @param {{dt: number, bass: number, beat: boolean}} scene */
    step({ dt, bass, beat }) {
      for (let i = 0; i < RINGS; i++) ages[i] += dt;
      cooldown -= dt;

      const rising = bass > average * HIT_RATIO && bass > HIT_FLOOR;
      average += (bass - average) * Math.min(1, dt * AVERAGE_RATE);

      if ((beat || rising) && cooldown <= 0) {
        ages[next] = 0;
        power[next] = Math.min(1, 0.3 + bass);
        next = (next + 1) % RINGS;
        cooldown = HIT_COOLDOWN;
      }
    },
  };
}

/** The shockwaves, or null where WebGL is unavailable. */
export function shockwaveRenderer(canvas) {
  let kick = 0;
  const waves = shockwaves();

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: SHADER_SCALE,
    spectrum: true,
    uniforms: {
      // agesA is read first each frame, so it moves the rings on.
      agesA: {
        type: 'vec4',
        value: (scene) => {
          waves.step(scene);
          return waves.ages.slice(0, 4);
        },
      },
      agesB: { type: 'vec4', value: () => waves.ages.slice(4, 8) },
      powerA: { type: 'vec4', value: () => waves.power.slice(0, 4) },
      powerB: { type: 'vec4', value: () => waves.power.slice(4, 8) },
      kick: { type: 'float', value: ({ pulse, dt }) => (kick = kickLevel(kick, pulse, dt)) },
    },
  });
}
