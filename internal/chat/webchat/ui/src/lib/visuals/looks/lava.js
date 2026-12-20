// A lava lamp: six blobs of wax rising and sinking on slow paths, merging
// where they meet. The bass swells them and a kick (in the livelier moods)
// makes them wobble; the colours come from the cover, the glass stays dark.
import { fragmentRenderer } from '../gl.js';
import { kickLevel } from '../kick.js';
import { SHADER_SCALE } from '../renderers.js';

const SOURCE = `
void main() {
  vec2 uv = (gl_FragCoord.xy - 0.5 * resolution) / resolution.y;
  float field = 0.0;
  float hue = 0.0;
  for (int i = 0; i < 6; i++) {
    float f = float(i);
    vec2 centre = vec2(
      0.55 * sin(time * (0.21 + f * 0.037) + f * 1.7) * resolution.x / resolution.y * 0.8,
      0.42 * sin(time * (0.13 + f * 0.029) + f * 2.9));
    float radius = (0.09 + 0.03 * sin(f * 3.1)) * (1.0 + 0.35 * bass + 0.25 * kick);
    float d = length(uv - centre) + 0.02 * kick * sin(uv.y * 30.0 + time * 4.0);
    float share = radius * radius / max(d * d, 0.0001);
    field += share;
    hue += share * f / 6.0;
  }
  hue /= max(field, 0.0001);
  float wax = smoothstep(0.9, 1.25, field);
  float rim = smoothstep(0.75, 0.95, field) - wax;
  vec3 colour = palette(hue + time * 0.01) * (wax * (0.42 + 0.25 * bass) + rim * 0.6);
  vec3 glass = mix(vec3(0.015, 0.012, 0.02), c3 * 0.06, 0.5 + 0.5 * uv.y);
  gl_FragColor = vec4(glass + colour, 1.0);
}
`;

/** The lava lamp, or null where WebGL is unavailable. */
export function lavaRenderer(canvas) {
  let kick = 0;

  return fragmentRenderer(canvas, {
    source: SOURCE,
    scale: SHADER_SCALE,
    uniforms: {
      kick: { type: 'float', value: ({ pulse, dt }) => (kick = kickLevel(kick, pulse, dt)) },
    },
  });
}
