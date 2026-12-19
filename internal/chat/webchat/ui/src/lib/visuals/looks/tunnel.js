// Flying down a tunnel: the classic polar trick, angle and 1/distance as the
// wall's coordinates, so scrolling the depth flies you in. The bass is the
// speed, and the walls light up ring by ring from the spectrum: the bass
// near you, the highs far down the tunnel. The middle stays dark, so the
// panels in front of it keep their contrast.
import { fragmentRenderer } from '../gl.js';
import { SHADER_SCALE } from '../renderers.js';

const SOURCE = `
void main() {
  vec2 uv = (gl_FragCoord.xy - 0.5 * resolution) / min(resolution.x, resolution.y);
  float r = max(length(uv), 0.001);
  float a = atan(uv.y, uv.x);
  float depth = 0.5 / r;
  float z = depth + travel;

  // Rings rushing past (two per unit of depth, so several are always in
  // view), and panels round the wall that twist slowly.
  float ring = pow(0.5 + 0.5 * cos(z * TAU * 2.0), 6.0);
  float panel = pow(0.5 + 0.5 * cos(a * 8.0 + z * 0.6), 3.0);

  // Near is bass, far is highs.
  float level = texture2D(spectrum, vec2(clamp((depth - 0.5) / 4.0, 0.0, 1.0), 0.5)).r;

  // abs(a) keeps the colour seamless where the angle wraps round.
  vec3 wall = palette(abs(a) / PI * 0.5 + z * 0.04);
  float light = (0.25 + 0.75 * level) * (0.85 * ring + 0.3 * panel) + 0.05;
  float fog = smoothstep(0.02, 0.5, r);
  vec3 colour = wall * light * fog * (0.65 + 0.45 * bass + 0.12 * pulse);
  gl_FragColor = vec4(colour, 1.0);
}
`;

/** Depth flown per second: a crawl in silence, a rush on a heavy kick. */
const CRUISE = 0.5;
const RUSH = 2.2;

/** The tunnel, or null where WebGL is unavailable. */
export function tunnelRenderer(canvas) {
  let travel = 0;

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: SHADER_SCALE,
    spectrum: true,
    uniforms: {
      travel: { type: 'float', value: ({ dt, bass }) => (travel += dt * (CRUISE + RUSH * bass)) },
    },
  });
}
