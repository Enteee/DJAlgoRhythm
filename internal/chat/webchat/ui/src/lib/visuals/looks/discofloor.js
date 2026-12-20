// A disco floor: lit tiles running away to a horizon, a new pattern of tiles
// lighting on every beat, the cover's colours under them. The bass makes the
// lit tiles glow, the spectrum lights the far rows with the highs. Made for
// Party and Full Energy; the floor sits in the lower part of the wall.
import { fragmentRenderer } from '../gl.js';
import { SHADER_SCALE } from '../renderers.js';

/** Seconds of scene clock between two patterns when no beat comes. */
const PATTERN_EVERY = 0.6;
/** How fast the floor glides toward you, in tiles per second. */
const GLIDE = 0.4;

const SOURCE = `
void main() {
  vec2 uv = gl_FragCoord.xy / resolution;
  float horizon = 0.42;
  vec3 colour = vec3(0.012, 0.012, 0.02);
  if (uv.y < horizon) {
    // Perspective: the floor's depth from the screen's height.
    float depth = horizon - uv.y;
    float z = 0.25 / max(depth, 0.001);
    float x = (uv.x - 0.5) * z * resolution.x / resolution.y;
    vec2 cell = vec2(x * 2.0, z * 2.0 + travel);
    vec2 tile = floor(cell);
    vec2 inTile = fract(cell);
    float lit = step(0.62, hash(tile + vec2(pattern, pattern * 1.7)));
    float far = texture2D(spectrum, vec2(clamp(z / 12.0, 0.0, 1.0), 0.5)).r;
    float border = smoothstep(0.0, 0.06, inTile.x) * smoothstep(0.0, 0.06, inTile.y)
                 * smoothstep(1.0, 0.94, inTile.x) * smoothstep(1.0, 0.94, inTile.y);
    vec3 tileColour = palette(hash(tile) * 0.99);
    float light = lit * (0.35 + 0.6 * bass + 0.3 * pulse) + 0.05 + 0.2 * far;
    float fog = smoothstep(0.0, 0.25, depth);
    colour += tileColour * light * border * fog;
  } else {
    // A haze above the floor in the first colour.
    colour += c0 * 0.08 * (1.0 - (uv.y - horizon) / (1.0 - horizon)) * (0.6 + 0.6 * bass);
  }
  gl_FragColor = vec4(colour, 1.0);
}
`;

/** The disco floor, or null where WebGL is unavailable. */
export function discofloorRenderer(canvas) {
  let pattern = 0;
  let wait = 0;
  let travel = 0;

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: SHADER_SCALE,
    spectrum: true,
    uniforms: {
      pattern: {
        type: 'float',
        value: ({ dt, beat }) => {
          wait -= dt;
          if (beat || wait <= 0) {
            pattern = (pattern + 1) % 97;
            wait = PATTERN_EVERY;
          }
          return pattern;
        },
      },
      travel: { type: 'float', value: ({ dt }) => (travel += dt * GLIDE) },
    },
  });
}
