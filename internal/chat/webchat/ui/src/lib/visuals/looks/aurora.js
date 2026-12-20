// Northern lights: soft curtains hanging from the top of the sky, folding
// slowly along their length, in the cover's colours over a deep night. The
// bass lifts and brightens them, the highs make their hems shimmer. Made for
// the calm moods; the lower half stays dark for the panels.
import { fragmentRenderer } from '../gl.js';
import { SHADER_SCALE } from '../renderers.js';

const SOURCE = `
float curtain(vec2 uv, float seed, float speed) {
  // Where along the sky the curtain hangs, folding with slow noise.
  float fold = fbm(vec2(uv.x * 1.6 + seed, time * speed)) * 1.4;
  float hang = 0.62 + 0.18 * sin(uv.x * 2.3 + seed + time * speed * 2.0) + 0.1 * fold;
  // Bright at its hem, fading up into the sky.
  float above = uv.y - hang;
  float rays = 0.6 + 0.4 * noise(vec2(uv.x * 40.0 + seed * 7.0, time * 0.6));
  float body = exp(-max(above, 0.0) * (5.0 - 2.0 * bass)) * smoothstep(-0.03, 0.02, above);
  float hem = exp(-abs(above) * 40.0) * (0.5 + 0.8 * high);
  return (body * rays + hem) * smoothstep(0.0, 0.3, uv.x) * smoothstep(1.0, 0.7, uv.x);
}

void main() {
  vec2 uv = gl_FragCoord.xy / resolution;
  vec3 sky = mix(vec3(0.01, 0.015, 0.03), c3 * 0.08, uv.y);
  float a = curtain(uv, 0.0, 0.05);
  float b = curtain(uv + vec2(0.13, 0.04), 3.7, 0.035);
  float c = curtain(uv - vec2(0.21, -0.02), 8.1, 0.028);
  vec3 light = c0 * a + c1 * b * 0.8 + c2 * c * 0.6;
  float bright = 0.32 + 0.4 * bass + 0.2 * pulse;
  // Faint stars behind it all.
  float star = step(0.9975, hash(floor(gl_FragCoord.xy / 2.0))) * smoothstep(0.3, 0.9, uv.y) * 0.5;
  gl_FragColor = vec4(sky + light * bright + vec3(star), 1.0);
}
`;

/** The aurora, or null where WebGL is unavailable. */
export function auroraRenderer(canvas) {
  return fragmentRenderer(canvas, { source: SOURCE, scale: SHADER_SCALE });
}
