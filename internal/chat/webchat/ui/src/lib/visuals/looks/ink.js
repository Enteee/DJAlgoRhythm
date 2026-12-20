// Ink in water: clouds of the cover's colours blooming and curling slowly
// through a dark tank, folded by warped noise. The bass makes them billow, a
// kick (in the livelier moods) pushes a fresh plume through.
import { fragmentRenderer } from '../gl.js';
import { kickLevel } from '../kick.js';
import { SHADER_SCALE } from '../renderers.js';

const SOURCE = `
void main() {
  vec2 uv = (gl_FragCoord.xy - 0.5 * resolution) / resolution.y;
  float t = time * 0.18;
  vec2 q = vec2(fbm(uv * 1.4 + vec2(0.0, t)), fbm(uv * 1.4 + vec2(5.2, -t)));
  vec2 r = vec2(fbm(uv * 1.8 + 3.0 * q + vec2(1.7, 9.2) + t * 0.6),
                fbm(uv * 1.8 + 3.0 * q + vec2(8.3, 2.8) - t * 0.4));
  float ink = fbm(uv * 1.2 + (2.6 + 1.2 * bass + 1.5 * kick) * r);
  float cloud = smoothstep(0.45, 0.85, ink);
  float edge = smoothstep(0.42, 0.5, ink) - smoothstep(0.5, 0.6, ink);
  vec3 colour = palette(ink * 1.3 + length(q) * 0.4) * (cloud * (0.42 + 0.3 * bass + 0.3 * kick) + edge * 0.15);
  gl_FragColor = vec4(vec3(0.012, 0.012, 0.02) + colour, 1.0);
}
`;

/** The ink, or null where WebGL is unavailable. */
export function inkRenderer(canvas) {
  let kick = 0;

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: SHADER_SCALE,
    uniforms: {
      kick: { type: 'float', value: ({ pulse, dt }) => (kick = kickLevel(kick, pulse, dt)) },
    },
  });
}
