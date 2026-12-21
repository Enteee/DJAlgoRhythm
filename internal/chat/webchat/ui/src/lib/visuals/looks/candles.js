// Advent candles: four flames in a loose row across the upper middle of the
// wall, each on its candle and in its own warm halo, with faint smoke curling
// above. The highs make them flicker, the bass brightens the halos, and the
// mids sway the flames as if in a draught. Made for Christmas; the candles
// fade out before the bottom, where the panels sit.
import { fragmentRenderer } from '../gl.js';
import { SHADER_SCALE } from '../renderers.js';

const SOURCE = `
// A flame of height one whose base is at the origin: 0 outside, 1 in its core.
float flame(vec2 p) {
  if (p.y < -0.15 || p.y > 1.3) return 0.0;
  vec2 q = vec2(p.x * (2.2 + 2.6 * max(p.y, 0.0)), p.y - 0.35);
  float drop = length(vec2(q.x, q.y * 0.6));
  return smoothstep(0.42, 0.08, drop);
}

void main() {
  vec2 uv = gl_FragCoord.xy / resolution.y;
  float wide = resolution.x / resolution.y;
  vec3 colour = vec3(0.012, 0.01, 0.014);

  for (int i = 0; i < 4; i++) {
    float fi = float(i);
    // A loose row: not quite level, not quite even.
    vec2 base = vec2((0.2 + 0.2 * fi + 0.02 * sin(fi * 2.3)) * wide, 0.6 + 0.03 * sin(fi * 1.7));
    float flicker = 1.0 + (noise(vec2(time * 9.0, fi * 3.0)) - 0.5) * (0.25 + 0.6 * high);
    float size = 0.07 * flicker;
    vec2 p = (uv - base) / size;
    // The draught bends the flame more the higher up it is.
    float sway = (0.18 * sin(time * 1.2 + fi * 1.9) + 0.12 * (noise(vec2(time * 2.0, fi)) - 0.5)) * (0.4 + mid);
    p.x -= sway * max(p.y, 0.0) * max(p.y, 0.0);
    float f = flame(p);
    vec3 fire = mix(c2, vec3(1.0, 0.95, 0.82), smoothstep(0.3, 0.9, f));
    colour += fire * f * 0.85;

    // The halo.
    float far = length(uv - base - vec2(0.0, size * 0.4));
    colour += mix(c2, c0, 0.3) * exp(-far * 9.0) * (0.12 + 0.22 * bass) * flicker;

    // The candle: lit from its flame, fading into the dark below.
    float body = step(abs(uv.x - base.x), 0.022) * step(uv.y, base.y - 0.008) * step(base.y - 0.3, uv.y);
    float lit = exp(-(base.y - uv.y) * 7.0);
    colour += c0 * body * (0.08 + 0.3 * lit) * (0.8 + 0.2 * flicker);

    // Smoke: a faint curl rising above the flame.
    vec2 s = uv - base - vec2(0.0, size * 1.3);
    float smoke = fbm(vec2(s.x * 30.0 + sin(s.y * 12.0 - time) * 1.5, s.y * 6.0 - time * 0.6));
    colour += vec3(0.05) * smoke * exp(-abs(s.x) * 60.0) * smoothstep(0.0, 0.05, s.y) * exp(-s.y * 6.0);
  }

  gl_FragColor = vec4(colour, 1.0);
}
`;

/** The candles, or null where WebGL is unavailable. */
export function candlesRenderer(canvas) {
  // A dimmer wall than the other looks, so the flames glow out of it.
  return fragmentRenderer(canvas, { source: SOURCE, scale: SHADER_SCALE, wall: 0.6 });
}
