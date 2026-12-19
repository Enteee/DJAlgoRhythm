// The 80s sunset drive: a neon grid floor scrolling towards a striped sun,
// with a skyline of mountains that is the spectrum, mirrored round the sun.
// The bass is the speed and pumps the sun; a kick lurches the car forward,
// swells the sun and blazes the grid; the mountains jump with the spectrum.
import { fragmentRenderer } from '../gl.js';
import { kickLevel } from '../kick.js';
import { SHADER_SCALE } from '../renderers.js';

const SOURCE = `
const float HORIZON = 0.42;

vec3 sky(vec2 uv, vec2 p, float aspect) {
  float h = (uv.y - HORIZON) / (1.0 - HORIZON);
  vec3 colour = mix(c1 * 0.22, vec3(0.015, 0.0, 0.04), sqrt(h));

  // The sun, striped across its lower half; the stripes drift down.
  vec2 centre = vec2(0.0, HORIZON + 0.2);
  float radius = 0.17 + 0.07 * bass + 0.05 * kick;
  float d = length(p - centre);
  float sy = (p.y - (centre.y - radius)) / (2.0 * radius);
  float stripes = sy < 0.55 ? step(0.38 + 0.25 * (0.55 - sy), fract(sy * 9.0 - time * 0.25)) : 1.0;
  vec3 sun = mix(c0, c3, clamp(sy, 0.0, 1.0)) * (0.45 + 0.6 * bass + 0.7 * kick);
  colour = mix(colour, sun, smoothstep(radius, radius - 0.004, d) * stripes);
  colour += sun * 0.22 * exp(-7.0 * max(d - radius, 0.0));

  // Mountains: the spectrum mirrored, bass by the sun, highs at the edges.
  float x = clamp(abs(p.x) / (0.5 * aspect), 0.0, 1.0);
  float level = texture2D(spectrum, vec2(x * 0.9, 0.5)).r;
  float ridge = HORIZON + 0.02 + 0.26 * level * (0.35 + 0.65 * x);
  if (uv.y < ridge) {
    colour = c2 * 0.05 + c2 * 0.4 * smoothstep(ridge - 0.006, ridge, uv.y);
  }
  return colour;
}

vec3 floorGrid(vec2 uv, vec2 p) {
  float d = HORIZON - uv.y;
  float z = 0.22 / max(d, 0.0005);
  // GRID cells per unit of floor: dense enough to read as a grid up close.
  const float GRID = 5.0;
  vec2 cell = abs(fract(vec2(p.x * z, z + travel) * GRID) - 0.5);
  // Lines keep about the same width on screen however far away they are.
  float width = clamp(0.012 * z * GRID, 0.02, 0.2);
  float line = max(smoothstep(0.5 - width, 0.5, cell.x), smoothstep(0.5 - width, 0.5, cell.y));
  // Far lines would only shimmer; they fade into the horizon instead.
  float fade = clamp(d * 4.0, 0.0, 1.0);
  vec3 colour = c1 * 0.05 + c0 * line * fade * (0.3 + 0.7 * bass + 1.6 * kick);
  colour += c3 * (0.35 + 0.9 * kick) * exp(-90.0 * d);
  return colour;
}

void main() {
  vec2 uv = gl_FragCoord.xy / resolution;
  float aspect = resolution.x / resolution.y;
  vec2 p = vec2((uv.x - 0.5) * aspect, uv.y);
  vec3 colour = uv.y > HORIZON ? sky(uv, p, aspect) : floorGrid(uv, p);
  gl_FragColor = vec4(colour * 0.85, 1.0);
}
`;

const CRUISE = 0.6;
const RUSH = 4.0;
/** Extra speed at a full kick: the lurch. */
const LURCH = 6;

/** The sunset drive, or null where WebGL is unavailable. */
export function outrunRenderer(canvas) {
  let travel = 0;
  let kick = 0;

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: SHADER_SCALE,
    spectrum: true,
    uniforms: {
      kick: { type: 'float', value: ({ pulse, dt }) => (kick = kickLevel(kick, pulse, dt)) },
      travel: { type: 'float', value: ({ dt, bass }) => (travel += dt * (CRUISE + RUSH * bass + LURCH * kick)) },
    },
  });
}
