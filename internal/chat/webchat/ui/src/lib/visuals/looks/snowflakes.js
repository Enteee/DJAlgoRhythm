// Snowflakes: a few large six-fold ice crystals drifting down a winter night,
// each slowly turning, its arms grown with side branches like a real
// dendrite. The crystals keep their shape and drift on the clock alone, so
// nothing shakes with the beat: the bass only brightens the ice a little and
// the highs light glints along it. Made for Christmas; dimmer toward the
// bottom, where the panels sit.
import { fragmentRenderer } from '../gl.js';
import { SHADER_SCALE } from '../renderers.js';

const SOURCE = `
// One side branch at 60 degrees off the arm, starting at x0 along it.
float branch(vec2 q, float x0, float reach) {
  vec2 d = q - vec2(x0, 0.0);
  float along = dot(d, vec2(0.5, 0.866));
  float across = abs(dot(d, vec2(-0.866, 0.5)));
  float len = max(reach - x0, 0.0) * 0.55;
  return smoothstep(0.03, 0.0, across) * step(0.0, along) * smoothstep(len, len - 0.05, along);
}

// A crystal of radius one centred at the origin: 0 outside, about 1 on the ice.
float flake(vec2 p) {
  float r = length(p);
  if (r > 1.1) return 0.0;
  // Fold into one twelfth: every arm and both its sides become the same.
  float a = mod(atan(p.y, p.x), PI / 3.0);
  a = abs(a - PI / 6.0);
  vec2 q = r * vec2(cos(a), sin(a));

  float reach = 0.9;
  float arm = smoothstep(0.035, 0.0, q.y) * smoothstep(reach, reach - 0.05, q.x);
  // Branches every quarter of the arm; the neighbouring cell's reaches over.
  float cell = floor(q.x * 4.0);
  float side = max(branch(q, (cell + 0.5) / 4.0, reach), branch(q, (cell - 0.5) / 4.0, reach));
  float hub = smoothstep(0.14, 0.0, r);
  return max(max(arm, side), hub) + exp(-r * 3.0) * 0.12;
}

void main() {
  vec2 uv = gl_FragCoord.xy / resolution.y;
  float wide = resolution.x / resolution.y;
  float low = gl_FragCoord.y / resolution.y;

  vec3 sky = mix(vec3(0.008, 0.012, 0.03), c1 * 0.05, low);
  vec3 ice = vec3(0.0);

  for (int i = 0; i < 6; i++) {
    float fi = float(i);
    float seed = hash(vec2(fi, 3.7));
    float size = 0.1 + 0.1 * hash(vec2(fi, 9.1));
    float fall = 0.012 + 0.012 * seed;
    vec2 centre = vec2(
      // One to each sixth of the width, so they never bunch up.
      ((fi + 0.2 + 0.6 * seed) / 6.0 + 0.04 * sin(time * 0.2 + fi)) * wide,
      1.25 - fract(time * fall + seed) * 1.5
    );
    float spin = time * (0.05 + 0.05 * seed) * (mod(fi, 2.0) * 2.0 - 1.0);
    vec2 p = (uv - centre) / size;
    p = mat2(cos(spin), -sin(spin), sin(spin), cos(spin)) * p;
    float shape = flake(p);
    // Glints: specks of the ice that catch the light with the highs.
    float glint = step(0.97, hash(floor(p * 18.0) + floor(time * 6.0))) * high * shape;
    ice += mix(c3, c2, 0.25 + 0.25 * seed) * shape * (0.3 + 0.08 * bass) + c3 * glint * 0.6;
  }

  float fade = 0.45 + 0.55 * smoothstep(0.0, 0.45, low);
  gl_FragColor = vec4(sky + ice * fade, 1.0);
}
`;

/** The snowflakes, or null where WebGL is unavailable. */
export function snowflakesRenderer(canvas) {
  return fragmentRenderer(canvas, { source: SOURCE, scale: SHADER_SCALE });
}
