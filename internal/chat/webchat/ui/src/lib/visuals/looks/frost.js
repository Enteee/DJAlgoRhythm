// Frost on a window, in three bands from the edge of the screen inward: a
// thick crust of ice along the edge, nearly solid and grainy with facets that
// each catch the light their own way, ragged where it ends and reaching
// furthest into the corners; then ice flowers, six-armed branching crystals
// of every size and turn, overlapping, dense by the crust and thinning out;
// then clear glass in the middle, with a faint haze between. The ice takes a
// little of the wall's colours (wall.js), as if lit by the room behind.
//
// The frost only breathes slowly, so it never twitches with the music; the
// bass barely brightens it, and the highs make a facet glint here and there.
// Made for Christmas.
import { fragmentRenderer } from '../gl.js';

/**
 * Drawn at half resolution rather than the shaders' third: the crystals'
 * arms are too fine for a third, and break up into dots.
 */
export const FROST_SCALE = 0.5;
/** How deep the crust reaches in from the edge, in screen heights. */
export const CRUST = 0.09;
/** How deep the ice flowers reach in from the edge, in screen heights. */
export const REACH = 0.3;

const SOURCE = `
vec2 hash2(vec2 p) {
  return vec2(hash(p), hash(p + 17.31));
}

// One side branch at 60 degrees off an arm, starting x0 along it.
float branch(vec2 q, float x0, float reach) {
  vec2 d = q - vec2(x0, 0.0);
  float along = dot(d, vec2(0.5, 0.866));
  float across = abs(dot(d, vec2(-0.866, 0.5)));
  float len = max(reach - x0, 0.0) * 0.5;
  return smoothstep(0.06, 0.0, across) * step(0.0, along) * smoothstep(len, len - 0.06, along);
}

// A six-armed crystal of radius one at the origin: 0 off it, 1 on the ice.
float crystal(vec2 p) {
  float r = length(p);
  if (r > 1.0) return 0.0;
  // Fold into one twelfth: every arm and both its sides are the same.
  float a = mod(atan(p.y, p.x), PI / 3.0);
  a = abs(a - PI / 6.0);
  vec2 q = r * vec2(cos(a), sin(a));
  float arm = smoothstep(0.06, 0.0, q.y) * smoothstep(0.95, 0.85, q.x);
  float cell = floor(q.x * 4.0);
  float side = max(branch(q, (cell + 0.5) / 4.0, 0.95), branch(q, (cell - 0.5) / 4.0, 0.95));
  return max(arm, side) * (1.0 - 0.5 * r);
}

// Ice flowers on a grid of cells: in each cell, maybe a crystal, more likely
// the deeper in the frost; the brightest of the neighbours' at a point.
float flowers(vec2 g, float density) {
  vec2 cell = floor(g);
  float ice = 0.0;
  for (int y = -1; y <= 1; y++) {
    for (int x = -1; x <= 1; x++) {
      vec2 c = cell + vec2(float(x), float(y));
      if (hash(c + 2.3) > density) continue;
      vec2 seed = c + 0.2 + 0.6 * hash2(c);
      float size = 0.45 + 0.6 * hash(c + 7.7);
      float spin = hash(c + 5.1) * TAU;
      vec2 p = (g - seed) / size;
      p = mat2(cos(spin), -sin(spin), sin(spin), cos(spin)) * p;
      ice = max(ice, crystal(p) * (0.6 + 0.4 * hash(c + 9.2)));
    }
  }
  return ice;
}

// Facets of the crust, a cell of ice each: (how it is lit, how near its border).
vec2 facets(vec2 g) {
  vec2 cell = floor(g);
  float best = 9.0;
  float second = 9.0;
  vec2 id = vec2(0.0);
  for (int y = -1; y <= 1; y++) {
    for (int x = -1; x <= 1; x++) {
      vec2 c = cell + vec2(float(x), float(y));
      float d = length(g - c - hash2(c));
      if (d < best) {
        second = best;
        best = d;
        id = c;
      } else if (d < second) {
        second = d;
      }
    }
  }
  return vec2(hash(id), second - best);
}

void main() {
  vec2 uv = gl_FragCoord.xy / resolution;
  float wide = resolution.x / resolution.y;
  vec2 p = vec2(uv.x * wide, uv.y);
  vec3 colour = vec3(0.012, 0.012, 0.02);

  // How far from the edge of the screen, a little less in the corners, and
  // made ragged; the whole frost breathes slowly.
  vec2 fromEdge = vec2(min(p.x, wide - p.x), min(p.y, 1.0 - p.y));
  float corner = 1.0 - smoothstep(0.0, 0.5, max(fromEdge.x, fromEdge.y));
  float depth = min(fromEdge.x, fromEdge.y) - 0.1 * corner;
  depth += 0.07 * (fbm(p * 3.0 + 3.0) - 0.5) - 0.015 * sin(time * 0.12);
  if (depth > ${REACH.toFixed(3)}) {
    gl_FragColor = vec4(colour, 1.0);
    return;
  }

  vec3 room = (c0 + c1 + c2 + c3) * 0.25;
  vec3 ice = mix(vec3(0.85, 0.93, 1.0), room, 0.2);
  float lift = 0.95 + 0.1 * bass;

  // The flowers: dense by the crust, thinning toward the clear glass.
  float frosted = smoothstep(${REACH.toFixed(3)}, 0.04, depth);
  float big = flowers(p * 9.0, frosted * 0.9);
  float small = flowers(p * 17.0 + 0.37, frosted * 0.95);
  float lace = max(big, small * 0.85);
  colour = mix(colour, ice, frosted * frosted * 0.12);
  colour += ice * lace * 0.32 * lift;

  // The crust: nearly solid ice along the edge, its facets each lit their
  // own way, with fine grain, ragged where it ends.
  float crust = smoothstep(${CRUST.toFixed(3)}, 0.0, depth + 0.03 * (noise(p * 14.0) - 0.5));
  // Cloudy, finely faceted, and whitest right at the edge.
  vec2 facet = facets(p * 70.0);
  float cloud = fbm(p * 9.0 + 1.3);
  float shine = 0.3 + 0.08 * facet.x + 0.05 * smoothstep(0.06, 0.0, facet.y) + 0.16 * cloud;
  shine *= 1.0 + 0.45 * smoothstep(0.05, 0.0, depth);
  float grain = (hash(floor(gl_FragCoord.xy)) - 0.5) * 0.05;
  colour = mix(colour, ice * (shine + grain) * lift, crust * 0.92);

  // Now and then a facet catches the light with the highs.
  float glint = step(0.996, hash(floor(gl_FragCoord.xy / 1.5) + floor(time * 3.0))) * high * max(crust, lace);
  colour += vec3(glint * 0.5);

  gl_FragColor = vec4(colour, 1.0);
}
`;

/** The frosted window, or null where WebGL is unavailable. */
export function frostRenderer(canvas) {
  return fragmentRenderer(canvas, { source: SOURCE, scale: FROST_SCALE });
}
