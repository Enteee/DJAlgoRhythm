// Flying through a fractal: a winding tube whose walls are carved by a
// kaliset fold, raymarched. The bass is the speed, a kick lurches you forward
// and widens the view, the mids reshape the folds, and the colours come from
// the cover. The expensive look: it draws a quarter of the
// pixels and caps the march, and is the one to watch on a 4K wall.
import { fragmentRenderer } from '../gl.js';
import { kickLevel } from '../kick.js';

/** A quarter of the pixels: a march per pixel is the costliest thing here. */
export const FLYTHROUGH_SCALE = 1 / 4;
const STEPS = 48;
const FOLDS = 5;

const SOURCE = `
float trap;

vec2 path(float z) {
  return vec2(sin(z * 0.3) * 0.5, cos(z * 0.23) * 0.4);
}

// A winding tube whose wall is carved by a kaliset fold: the fold's orbit
// trap pushes the wall in and out, and later colours it.
float field(vec3 p) {
  vec3 q = p;
  q.xy -= path(p.z);

  vec3 k = abs(mod(p * 0.7, 2.0) - 1.0);
  trap = 10.0;
  for (int i = 0; i < ${FOLDS}; i++) {
    k = abs(k) / max(dot(k, k), 0.001) - vec3(fold);
    trap = min(trap, length(k));
  }
  float wall = 1.2 + 0.4 * clamp(trap, 0.0, 1.0);
  // Not an exact distance, so the march steps a little short of it.
  return (wall - length(q.xy)) * 0.6;
}

void main() {
  vec2 uv = (gl_FragCoord.xy - 0.5 * resolution) / min(resolution.x, resolution.y);
  vec3 origin = vec3(path(travel), travel);
  vec3 ahead = vec3(path(travel + 1.0), travel + 1.0);
  vec3 forward = normalize(ahead - origin);
  vec3 right = normalize(cross(vec3(0.0, 1.0, 0.0), forward));
  vec3 up = cross(forward, right);
  vec3 ray = normalize(forward + (0.9 + 0.6 * kick) * (uv.x * right + uv.y * up));

  float t = 0.05;
  float steps = 0.0;
  for (int i = 0; i < ${STEPS}; i++) {
    float d = field(origin + ray * t);
    if (d < 0.003 * t || t > 14.0) break;
    t += d;
    steps += 1.0;
  }

  // Crevices take more steps: darker, like ambient occlusion. Far is fog.
  float light = 1.0 - steps / ${STEPS}.0;
  vec3 colour = palette(trap * 0.8 + t * 0.04 + time * 0.02) * (0.35 + 0.65 * light) * exp(-0.14 * t);
  colour += palette(trap) * 0.25 * smoothstep(0.15, 0.0, trap) * exp(-0.1 * t);
  gl_FragColor = vec4(colour * (0.35 + 0.8 * bass + 1.0 * kick), 1.0);
}
`;

const CRUISE = 0.35;
const RUSH = 2.8;
/** Extra depth per second at a full kick: the lurch. */
const LURCH = 4.5;
/** The kaliset's fold, and how much the mids add to it: the carving changes. */
const FOLD = 0.62;
const FOLD_MID = 0.35;
const FOLD_RATE = 0.08;

/** The fractal fly-through, or null where WebGL is unavailable. */
export function flythroughRenderer(canvas) {
  let travel = 0;
  let fold = FOLD;
  let kick = 0;

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: FLYTHROUGH_SCALE,
    uniforms: {
      kick: { type: 'float', value: ({ pulse, dt }) => (kick = kickLevel(kick, pulse, dt)) },
      travel: { type: 'float', value: ({ dt, bass }) => (travel += dt * (CRUISE + RUSH * bass + LURCH * kick)) },
      fold: {
        type: 'float',
        value: ({ mid }) => (fold += (FOLD + FOLD_MID * mid - fold) * FOLD_RATE),
      },
    },
  });
}
