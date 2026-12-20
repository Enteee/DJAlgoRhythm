// Ripples on still water: drops fall one after another at random places and
// rings spread from each, fading as they go. In the livelier moods every beat
// drops one more. The water takes the cover's colours, dark in between.
import { fragmentRenderer } from '../gl.js';
import { SHADER_SCALE } from '../renderers.js';

/** Seconds of scene clock between two drops in silence. */
const DROP_EVERY = 1.6;
/** How fast a ring spreads, in screen heights per second of scene clock. */
const SPREAD = 0.35;

const SOURCE = `
float ring(vec2 uv, vec3 drop) {
  float age = drop.z;
  float d = length(uv - drop.xy);
  float front = age * ${SPREAD};
  return sin((d - front) * 60.0) * exp(-abs(d - front) * 14.0) * exp(-age * 0.7) * smoothstep(0.0, 0.2, age);
}

void main() {
  vec2 uv = (gl_FragCoord.xy - 0.5 * resolution) / resolution.y;
  float height = ring(uv, d0) + ring(uv, d1) + ring(uv, d2) + ring(uv, d3);
  vec3 water = palette(0.3 + uv.x * 0.2 + uv.y * 0.1) * (0.06 + 0.04 * bass);
  vec3 light = palette(0.6 + height * 0.2) * max(height, 0.0) * (0.45 + 0.4 * bass);
  gl_FragColor = vec4(water + light, 1.0);
}
`;

/** The ripples, or null where WebGL is unavailable. */
export function ripplesRenderer(canvas) {
  // x, y and age of the four drops spreading at once; a new one replaces the oldest.
  const drops = [0, 1, 2, 3].map((i) => [0, 0, 99 + i]);
  let next = 0;
  let wait = 0;

  /** Ages the drops and lets a new one fall when it is time, or on a beat. */
  function stir({ dt, beat }) {
    wait -= dt;
    if (wait <= 0 || beat) {
      const aspect = canvas.width / Math.max(1, canvas.height);
      drops[next] = [(Math.random() - 0.5) * aspect * 0.9, (Math.random() - 0.5) * 0.8, 0];
      next = (next + 1) % drops.length;
      wait = DROP_EVERY;
    }
    for (const drop of drops) drop[2] += dt;
  }

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: SHADER_SCALE,
    uniforms: {
      // d0 is read first each frame, so it moves the water on.
      d0: {
        type: 'vec3',
        value: (scene) => {
          stir(scene);
          return drops[0];
        },
      },
      d1: { type: 'vec3', value: () => drops[1] },
      d2: { type: 'vec3', value: () => drops[2] },
      d3: { type: 'vec3', value: () => drops[3] },
    },
  });
}
