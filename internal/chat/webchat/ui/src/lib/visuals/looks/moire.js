// Acid lines: three gratings laid over each other, two straight and slightly
// rotated against each other, one of rings, so their interference crawls
// across the wall as liquid patterns. The bass slides the lines (and splits
// the colours a touch), the mids turn the gratings, the highs make them finer.
import { fragmentRenderer } from '../gl.js';
import { SHADER_SCALE } from '../renderers.js';

const SOURCE = `
float pattern(vec2 uv, float r, vec2 d1, vec2 d2, float density, float shift) {
  float g1 = sin(dot(uv, d1) * density + phase + shift);
  float g2 = sin(dot(uv, d2) * density * 1.037 - phase * 0.8 + shift);
  float g3 = sin(r * density * 0.8 - phase * 1.3 + shift);
  return smoothstep(0.15, 0.95, g1 * g2 + 0.5 * g2 * g3);
}

void main() {
  vec2 uv = (gl_FragCoord.xy - 0.5 * resolution) / min(resolution.x, resolution.y);
  float r = length(uv);
  float density = 34.0 + 22.0 * high;
  float a1 = turn + time * 0.04;
  float a2 = turn * 0.7 - time * 0.031 + 0.35;
  vec2 d1 = vec2(cos(a1), sin(a1));
  vec2 d2 = vec2(cos(a2), sin(a2));

  // The same pattern a hair apart for red, green and blue: a rainbow edge.
  float split = 0.35 + 1.2 * bass;
  vec3 lines = vec3(
    pattern(uv, r, d1, d2, density, -split),
    pattern(uv, r, d1, d2, density, 0.0),
    pattern(uv, r, d1, d2, density, split)
  );

  vec3 tint = palette(r * 0.6 + time * 0.03);
  vec3 colour = mix(tint * lines, lines * 0.6, 0.25) * (0.4 + 0.3 * bass + 0.1 * pulse);
  colour *= 1.0 - 0.55 * smoothstep(0.4, 1.2, r);
  gl_FragColor = vec4(colour, 1.0);
}
`;

/** How fast the lines slide (radians of phase per second), and turn. */
const SLIDE = 0.5;
const SLIDE_BASS = 3.0;
const TURN = 0.02;
const TURN_MID = 0.22;

/** The acid lines, or null where WebGL is unavailable. */
export function moireRenderer(canvas) {
  let phase = 0;
  let turn = 0;

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: SHADER_SCALE,
    uniforms: {
      phase: { type: 'float', value: ({ dt, bass }) => (phase += dt * (SLIDE + SLIDE_BASS * bass)) },
      turn: { type: 'float', value: ({ dt, mid }) => (turn += dt * (TURN + TURN_MID * mid)) },
    },
  });
}
