// The two backgrounds the big screen alternates between. Each takes a canvas
// and draws one frame from a scene: the palette (four RGB triples, 0–255),
// the music levels (0–1) and a running clock that already includes the
// music's speed. Both are deliberately dim: they sit behind text that has to
// be readable from across a room.

const BLOB_COUNT = 5;
/** Blobs are blurred by nature, so half resolution looks the same. */
export const BLOB_SCALE = 0.5;
/** The shader is the expensive one; a third of the pixels keeps 4K smooth. */
export const SHADER_SCALE = 1 / 3;

const BACKGROUND = [15, 17, 21];

/**
 * @typedef {{
 *   palette: number[][],
 *   time: number,
 *   bass: number,
 *   mid: number,
 *   high: number,
 *   pulse: number,
 * }} Scene
 */

/** Soft colour blobs drifting on slow Lissajous paths. */
export function blobRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  return {
    scale: BLOB_SCALE,

    /** @param {Scene} scene */
    draw({ palette, time, bass, pulse }) {
      const { width, height } = canvas;
      const size = Math.min(width, height);

      context.globalCompositeOperation = 'source-over';
      context.fillStyle = `rgb(${BACKGROUND.join()})`;
      context.fillRect(0, 0, width, height);
      context.globalCompositeOperation = 'lighter';

      for (let i = 0; i < BLOB_COUNT; i++) {
        const [r, g, b] = palette[i % palette.length];
        // Each blob its own pair of incommensurate frequencies, so the pattern
        // never visibly repeats.
        const x = width * (0.5 + 0.38 * Math.sin(time * (0.31 + i * 0.07) + i * 1.7));
        const y = height * (0.5 + 0.34 * Math.cos(time * (0.23 + i * 0.05) + i * 2.3));
        const radius = size * (0.42 + 0.08 * (i % 2)) * (1 + 0.25 * bass);
        // Brightness lift on a beat, capped at 15%.
        const alpha = 0.5 * (1 + 0.15 * pulse);

        const gradient = context.createRadialGradient(x, y, 0, x, y, radius);
        gradient.addColorStop(0, `rgba(${r},${g},${b},${alpha})`);
        gradient.addColorStop(1, `rgba(${r},${g},${b},0)`);
        context.fillStyle = gradient;
        context.fillRect(0, 0, width, height);
      }
    },

    destroy() {},
  };
}

const VERTEX = `
attribute vec2 position;
void main() { gl_Position = vec4(position, 0.0, 1.0); }
`;

// Domain-warped fbm (the "warped noise" technique): noise whose input is
// itself displaced by noise, which reads as smoke or liquid. Bass zooms in,
// the clock (sped up by the mids) moves it, the highs add fine shimmer.
const FRAGMENT = `
precision mediump float;
uniform vec2 resolution;
uniform float time;
uniform float bass;
uniform float high;
uniform float pulse;
uniform vec3 c0;
uniform vec3 c1;
uniform vec3 c2;
uniform vec3 c3;

float hash(vec2 p) {
  return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453);
}

float noise(vec2 p) {
  vec2 i = floor(p);
  vec2 f = fract(p);
  vec2 u = f * f * (3.0 - 2.0 * f);
  return mix(mix(hash(i), hash(i + vec2(1.0, 0.0)), u.x),
             mix(hash(i + vec2(0.0, 1.0)), hash(i + vec2(1.0, 1.0)), u.x), u.y);
}

float fbm(vec2 p) {
  float sum = 0.0;
  float amplitude = 0.5;
  for (int i = 0; i < 5; i++) {
    sum += amplitude * noise(p);
    p = p * 2.03 + vec2(1.7, 9.2);
    amplitude *= 0.5;
  }
  return sum;
}

void main() {
  vec2 uv = (gl_FragCoord.xy - 0.5 * resolution) / min(resolution.x, resolution.y);
  vec2 p = uv * (2.6 - 0.7 * bass);

  vec2 q = vec2(fbm(p + vec2(0.0, time * 0.12)), fbm(p + vec2(5.2, 1.3) - time * 0.08));
  vec2 r = vec2(fbm(p + 3.5 * q + vec2(1.7, 9.2) + time * 0.10),
                fbm(p + 3.5 * q + vec2(8.3, 2.8) - time * 0.06));
  float f = fbm(p + 3.0 * r);

  vec3 colour = mix(c0, c1, clamp(f * 1.6, 0.0, 1.0));
  colour = mix(colour, c2, clamp(length(q) * 0.9, 0.0, 1.0));
  colour = mix(colour, c3, clamp(r.x * r.x * 1.4, 0.0, 1.0));

  // Shimmer in the bright folds only, so it never flashes the whole wall.
  colour += high * 0.18 * pow(f, 6.0);

  float brightness = 0.5 + 0.2 * bass + 0.06 * pulse;
  gl_FragColor = vec4(colour * brightness * (0.6 + f), 1.0);
}
`;

function compile(gl, type, source) {
  const shader = gl.createShader(type);
  gl.shaderSource(shader, source);
  gl.compileShader(shader);

  if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) {
    gl.deleteShader(shader);
    return null;
  }

  return shader;
}

/** The warped-noise flow, or null where WebGL is unavailable. */
export function shaderRenderer(canvas) {
  const gl = canvas.getContext('webgl', { antialias: false, alpha: false, depth: false });
  if (!gl) return null;

  const vertex = compile(gl, gl.VERTEX_SHADER, VERTEX);
  const fragment = compile(gl, gl.FRAGMENT_SHADER, FRAGMENT);
  if (!vertex || !fragment) return null;

  const program = gl.createProgram();
  gl.attachShader(program, vertex);
  gl.attachShader(program, fragment);
  gl.linkProgram(program);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) return null;

  gl.useProgram(program);

  // One triangle that covers the screen.
  const buffer = gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
  const position = gl.getAttribLocation(program, 'position');
  gl.enableVertexAttribArray(position);
  gl.vertexAttribPointer(position, 2, gl.FLOAT, false, 0, 0);

  const uniform = (name) => gl.getUniformLocation(program, name);
  const at = {
    resolution: uniform('resolution'),
    time: uniform('time'),
    bass: uniform('bass'),
    high: uniform('high'),
    pulse: uniform('pulse'),
    colours: ['c0', 'c1', 'c2', 'c3'].map(uniform),
  };

  return {
    scale: SHADER_SCALE,

    /** @param {Scene} scene */
    draw({ palette, time, bass, high, pulse }) {
      gl.viewport(0, 0, canvas.width, canvas.height);
      gl.uniform2f(at.resolution, canvas.width, canvas.height);
      gl.uniform1f(at.time, time);
      gl.uniform1f(at.bass, bass);
      gl.uniform1f(at.high, high);
      gl.uniform1f(at.pulse, pulse);
      at.colours.forEach((location, i) => {
        const [r, g, b] = palette[i % palette.length];
        gl.uniform3f(location, r / 255, g / 255, b / 255);
      });
      gl.drawArrays(gl.TRIANGLES, 0, 3);
    },

    destroy() {
      gl.deleteBuffer(buffer);
      gl.deleteProgram(program);
      gl.deleteShader(vertex);
      gl.deleteShader(fragment);
    },
  };
}
