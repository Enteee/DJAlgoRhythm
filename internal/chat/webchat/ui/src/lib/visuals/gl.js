// The WebGL plumbing every shader look shares: one full-screen triangle, a
// fragment shader, and the scene handed over as uniforms. A look is then only
// its GLSL and, where it needs them, a few uniforms or textures of its own.
//
// Every fragment shader gets:
//   uniform vec2 resolution;  canvas size in pixels
//   uniform float time;        the scene clock (already faster with busy music)
//   uniform float bass, mid, high, pulse;
//   uniform vec3 c0, c1, c2, c3;  the cover's palette, 0-1
// and, when asked for:
//   uniform sampler2D spectrum;   64 log-spaced bands in .r, low notes at x = 0
//   uniform sampler2D cover;      the album cover (or a 1x1 palette pixel)
//   uniform float hasCover;       1 when cover is the real artwork
//
// Behind every look is the wall (looks/wall.js): a look's main() is renamed
// lookMain() and run first, then each pixel becomes the brighter of the look
// and the wall. A look only paints its own dark ground, as before.

import { WALL_GLSL } from './looks/wall.js';

const VERTEX = `
attribute vec2 position;
void main() { gl_Position = vec4(position, 0.0, 1.0); }
`;

/** The uniforms every look gets, in GLSL, to start a fragment shader with. */
export const PRELUDE = `
precision mediump float;
uniform vec2 resolution;
uniform float time;
uniform float bass;
uniform float mid;
uniform float high;
uniform float pulse;
uniform vec3 c0;
uniform vec3 c1;
uniform vec3 c2;
uniform vec3 c3;
uniform float wallShare;
`;

/** Shared GLSL helpers: hash noise, fbm, and a colour along the palette. */
export const HELPERS = `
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

// A colour at t (wrapping) along the four palette colours.
vec3 palette(float t) {
  t = fract(t) * 4.0;
  if (t < 1.0) return mix(c0, c1, t);
  if (t < 2.0) return mix(c1, c2, t - 1.0);
  if (t < 3.0) return mix(c2, c3, t - 2.0);
  return mix(c3, c0, t - 3.0);
}
`;

/** The real main(): the look's, then the wall under whatever it left dark. */
const LIFT = `
void main() {
  lookMain();
  gl_FragColor.rgb = max(gl_FragColor.rgb, wall(gl_FragCoord.xy / resolution) * wallShare);
}
`;

/** GLSL constants most looks want. */
export const CONSTANTS = `
const float PI = 3.14159265359;
const float TAU = 6.28318530718;
`;

function compile(gl, type, source) {
  const shader = gl.createShader(type);
  gl.shaderSource(shader, source);
  gl.compileShader(shader);

  if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) {
    console.warn('visuals: shader did not compile', gl.getShaderInfoLog(shader));
    gl.deleteShader(shader);
    return null;
  }

  return shader;
}

/** A texture with clamped edges and linear filtering, ready for any size. */
function makeTexture(gl) {
  const texture = gl.createTexture();
  gl.bindTexture(gl.TEXTURE_2D, texture);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);

  return texture;
}

/**
 * A look drawn by one fragment shader over the whole canvas, or null where
 * WebGL is unavailable or the shader does not compile (the caller then falls
 * back to the blobs).
 *
 * @param {HTMLCanvasElement} canvas
 * @param {{
 *   source: string,
 *   scale: number,
 *   spectrum?: boolean,
 *   cover?: boolean,
 *   uniforms?: Record<string, {type: 'float' | 'vec2' | 'vec3' | 'vec4', value: (scene: object) => number | number[]}>,
 *   wall?: number,
 * }} options source is the fragment shader body after PRELUDE; uniforms
 *   declares extra uniforms and how to get each one's value from a scene;
 *   wall (0-1) dims the wall behind it, for a look that wants a darker one
 */
export function fragmentRenderer(canvas, { source, scale, spectrum = false, cover = false, uniforms = {}, wall = 1 }) {
  const gl = canvas.getContext('webgl', { antialias: false, alpha: false, depth: false });
  if (!gl) return null;

  const textureUniforms = [
    spectrum ? 'uniform sampler2D spectrum;' : '',
    cover ? 'uniform sampler2D cover;\nuniform float hasCover;' : '',
  ].join('\n');
  const extra = Object.entries(uniforms)
    .map(([name, { type }]) => `uniform ${type} ${name};`)
    .join('\n');

  const vertex = compile(gl, gl.VERTEX_SHADER, VERTEX);
  // The look's own main() becomes lookMain(), and the wall (looks/wall.js)
  // lifts whatever it leaves darker than the wall.
  const body = `${CONSTANTS}${HELPERS}${WALL_GLSL}\n#define main lookMain\n${source}\n#undef main\n${LIFT}`;
  const fragment = compile(gl, gl.FRAGMENT_SHADER, `${PRELUDE}${textureUniforms}\n${extra}\n${body}`);
  if (!vertex || !fragment) return null;

  const program = gl.createProgram();
  gl.attachShader(program, vertex);
  gl.attachShader(program, fragment);
  gl.linkProgram(program);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) return null;

  gl.useProgram(program);
  gl.uniform1f(gl.getUniformLocation(program, 'wallShare'), wall);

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
    mid: uniform('mid'),
    high: uniform('high'),
    pulse: uniform('pulse'),
    colours: ['c0', 'c1', 'c2', 'c3'].map(uniform),
    extra: Object.entries(uniforms).map(([name, { value }]) => [uniform(name), value]),
  };

  const textures = [];
  let spectrumTexture = null;
  let spectrumBytes = null;
  if (spectrum) {
    spectrumTexture = makeTexture(gl);
    textures.push(spectrumTexture);
    gl.uniform1i(uniform('spectrum'), 0);
  }

  let coverTexture = null;
  let coverImage = undefined;
  if (cover) {
    coverTexture = makeTexture(gl);
    textures.push(coverTexture);
    gl.uniform1i(uniform('cover'), 1);
  }
  const hasCover = cover ? uniform('hasCover') : null;

  /** Uploads the spectrum as a strip of bytes, one texel per band. */
  function uploadSpectrum(values) {
    if (!spectrumBytes || spectrumBytes.length !== values.length) spectrumBytes = new Uint8Array(values.length);
    for (let i = 0; i < values.length; i++) spectrumBytes[i] = Math.round(Math.min(1, Math.max(0, values[i])) * 255);
    gl.activeTexture(gl.TEXTURE0);
    gl.bindTexture(gl.TEXTURE_2D, spectrumTexture);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.LUMINANCE, values.length, 1, 0, gl.LUMINANCE, gl.UNSIGNED_BYTE, spectrumBytes);
  }

  /** Uploads the cover once per new image; without one, a palette pixel stands in. */
  function uploadCover(image, palette) {
    gl.activeTexture(gl.TEXTURE1);
    gl.bindTexture(gl.TEXTURE_2D, coverTexture);
    if (image === coverImage && image) return;

    coverImage = image;
    if (image) {
      try {
        // Images are stored top row first; textures expect the bottom row.
        gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, true);
        gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, image);
        gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, false);
        gl.uniform1f(hasCover, 1);
        return;
      } catch {
        // A cross-origin or broken image cannot be a texture; fall through.
      }
    }
    const [r, g, b] = palette[0];
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, 1, 1, 0, gl.RGBA, gl.UNSIGNED_BYTE, new Uint8Array([r, g, b, 255]));
    gl.uniform1f(hasCover, 0);
  }

  return {
    scale,

    /** @param {import('./renderers.js').Scene} scene */
    draw(scene) {
      const { palette, time, bass, mid, high, pulse } = scene;
      gl.viewport(0, 0, canvas.width, canvas.height);
      gl.uniform2f(at.resolution, canvas.width, canvas.height);
      gl.uniform1f(at.time, time);
      gl.uniform1f(at.bass, bass);
      gl.uniform1f(at.mid, mid);
      gl.uniform1f(at.high, high);
      gl.uniform1f(at.pulse, pulse);
      at.colours.forEach((location, i) => {
        const [r, g, b] = palette[i % palette.length];
        gl.uniform3f(location, r / 255, g / 255, b / 255);
      });
      for (const [location, value] of at.extra) setUniform(gl, location, value(scene));
      if (spectrumTexture) uploadSpectrum(scene.spectrum);
      if (coverTexture) uploadCover(scene.cover ?? null, palette);
      gl.drawArrays(gl.TRIANGLES, 0, 3);
    },

    destroy() {
      for (const texture of textures) gl.deleteTexture(texture);
      gl.deleteBuffer(buffer);
      gl.deleteProgram(program);
      gl.deleteShader(vertex);
      gl.deleteShader(fragment);
      // Every song gets a fresh canvas; without this the old contexts piled
      // up until the browser dropped the oldest, a hitch now and then all night.
      gl.getExtension('WEBGL_lose_context')?.loseContext();
    },
  };
}

/** Sets a float or vecN uniform. */
function setUniform(gl, location, value) {
  if (typeof value === 'number') {
    gl.uniform1f(location, value);
    return;
  }
  const setters = { 2: 'uniform2fv', 3: 'uniform3fv', 4: 'uniform4fv' };
  gl[setters[value.length]](location, value);
}
