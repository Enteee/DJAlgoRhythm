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
 *   dt: number,
 *   bass: number,
 *   mid: number,
 *   high: number,
 *   pulse: number,
 *   spectrum: Float32Array,
 * }} Scene
 */

/** How many bands the spectrum looks ask for. */
export const SPECTRUM_BANDS = 64;

/** CSS colour from a palette entry, at an alpha. */
function rgba([r, g, b], alpha) {
  return `rgba(${Math.round(r)},${Math.round(g)},${Math.round(b)},${alpha})`;
}

/** Linear blend between two palette colours. */
function mixColour(a, b, t) {
  return [0, 1, 2].map((c) => a[c] + (b[c] - a[c]) * t);
}

/** A colour at position t (0-1) along the palette, wrapping round. */
function along(palette, t) {
  const scaled = (((t % 1) + 1) % 1) * palette.length;
  const i = Math.floor(scaled);
  return mixColour(palette[i], palette[(i + 1) % palette.length], scaled - i);
}

/** Paints the dark ground plus a soft glow of the first colour that breathes with the bass. */
function ground(context, width, height, palette, bass) {
  context.globalCompositeOperation = 'source-over';
  context.fillStyle = `rgb(${BACKGROUND.join()})`;
  context.fillRect(0, 0, width, height);

  const glow = context.createRadialGradient(
    width / 2,
    height / 2,
    0,
    width / 2,
    height / 2,
    Math.max(width, height) * 0.6,
  );
  glow.addColorStop(0, rgba(palette[0], 0.18 + 0.12 * bass));
  glow.addColorStop(1, rgba(palette[0], 0));
  context.fillStyle = glow;
  context.fillRect(0, 0, width, height);
}

/**
 * The mean of a slice of the spectrum, 0-1: the share of the bands from
 * `from` to `to` (both 0-1 of the range).
 */
function slice(spectrum, from, to) {
  const start = Math.floor(from * spectrum.length);
  const end = Math.max(start + 1, Math.floor(to * spectrum.length));
  let sum = 0;
  for (let i = start; i < end; i++) sum += spectrum[i];
  return sum / (end - start);
}

/**
 * Soft colour blobs on slow Lissajous paths. Each listens to its own part of
 * the spectrum -- the first to the bass, the last to the highs -- so they
 * swell and glow independently as the music moves between registers, and
 * all of them jump together on a beat.
 */
export function blobRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  // Each blob's share of the spectrum (0-1 of the log range).
  const bands = Array.from({ length: BLOB_COUNT }, (_, i) => [i / BLOB_COUNT, (i + 1) / BLOB_COUNT]);

  return {
    scale: BLOB_SCALE,

    /** @param {Scene} scene */
    draw({ palette, time, bass, pulse, spectrum }) {
      const { width, height } = canvas;
      const size = Math.min(width, height);

      context.globalCompositeOperation = 'source-over';
      context.fillStyle = `rgb(${BACKGROUND.join()})`;
      context.fillRect(0, 0, width, height);
      context.globalCompositeOperation = 'lighter';

      for (let i = 0; i < BLOB_COUNT; i++) {
        const [r, g, b] = palette[i % palette.length];
        const level = slice(spectrum, ...bands[i]);
        // Each blob its own pair of incommensurate frequencies, so the pattern
        // never visibly repeats; the scene clock already runs faster with
        // busier music.
        const x = width * (0.5 + 0.38 * Math.sin(time * (0.6 + i * 0.13) + i * 1.7));
        const y = height * (0.5 + 0.34 * Math.cos(time * (0.47 + i * 0.11) + i * 2.3));
        // Its own register swells it by up to 60%, a beat by another 25%.
        const radius = size * (0.3 + 0.06 * (i % 2)) * (1 + 0.6 * level + 0.25 * pulse + 0.15 * bass);
        // Brightness follows the same register; capped so nothing flashes.
        const alpha = Math.min(0.85, 0.22 + 0.5 * level + 0.12 * pulse);

        const gradient = context.createRadialGradient(x, y, 0, x, y, radius);
        gradient.addColorStop(0, `rgba(${r},${g},${b},${alpha})`);
        gradient.addColorStop(0.55, `rgba(${r},${g},${b},${alpha * 0.45})`);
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
// itself displaced by noise, which reads as smoke or liquid. The bass is its
// light and colour, the mids how much it curls, the highs a fine shimmer.
//
// The bass also pumps the scale. That reads as moving towards and away from
// the wall, which some people find dizzying on a big screen; it was taken out
// once and put back on request. If it bothers anyone, ZOOM is the knob.
const FRAGMENT = `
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
  // One gentle drift, the same way for every layer, and the bass zoom.
  const float ZOOM = 0.7;
  vec2 drift = vec2(0.035, 0.02) * time;
  vec2 p = uv * (2.6 - ZOOM * bass) + drift;

  // The mids set how much the smoke curls: busier music, busier folds,
  // without the picture moving towards or away from anyone.
  float warp = 1.8 + 1.6 * mid;
  vec2 q = vec2(fbm(p), fbm(p + vec2(5.2, 1.3)));
  vec2 r = vec2(fbm(p + warp * q + vec2(1.7, 9.2) + 0.03 * time),
                fbm(p + warp * q + vec2(8.3, 2.8) + 0.03 * time));
  float f = fbm(p + 3.0 * r);

  vec3 colour = mix(c0, c1, clamp(f * 1.6, 0.0, 1.0));
  colour = mix(colour, c2, clamp(length(q) * 0.9, 0.0, 1.0));
  colour = mix(colour, c3, clamp(r.x * r.x * 1.4, 0.0, 1.0));

  // Shimmer in the bright folds only, so it never flashes the whole wall.
  colour += high * 0.18 * pow(f, 6.0);

  // The bass is light and colour, not motion: the smoke glows up and leans
  // towards the cover's main colour on every kick.
  colour = mix(colour, c0, 0.35 * bass);
  float brightness = 0.38 + 0.5 * bass + 0.12 * pulse;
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
    mid: uniform('mid'),
    high: uniform('high'),
    pulse: uniform('pulse'),
    colours: ['c0', 'c1', 'c2', 'c3'].map(uniform),
  };

  return {
    scale: SHADER_SCALE,

    /** @param {Scene} scene */
    draw({ palette, time, bass, mid, high, pulse }) {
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

/** Fine enough for crisp bars, still well under full resolution. */
export const SPECTRUM_SCALE = 0.75;

/**
 * A ring of frequency bars, low notes at the top running round both sides so
 * the ring is symmetric. Each bar is coloured along the palette, and the ring
 * turns slowly with the music's clock.
 */
export function spectrumRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  return {
    scale: SPECTRUM_SCALE,

    /** @param {Scene} scene */
    draw({ palette, time, bass, pulse, spectrum }) {
      const { width, height } = canvas;
      const size = Math.min(width, height);
      const cx = width / 2;
      const cy = height / 2;
      const inner = size * (0.24 + 0.03 * bass);
      const reach = size * 0.2;
      const bands = spectrum.length;
      const step = Math.PI / bands;
      const barWidth = Math.max(1, ((2 * Math.PI * inner) / (2 * bands)) * 0.6);

      ground(context, width, height, palette, bass);
      context.globalCompositeOperation = 'lighter';
      context.lineCap = 'round';

      // Two passes: a wide faint one for glow, a narrow bright one on top.
      for (const [extra, alpha] of [
        [barWidth * 2.5, 0.12],
        [0, 0.55 + 0.1 * pulse],
      ]) {
        context.lineWidth = barWidth + extra;

        for (let i = 0; i < bands; i++) {
          const length = reach * (0.04 + spectrum[i]);
          context.strokeStyle = rgba(along(palette, i / bands), alpha);

          for (const side of [1, -1]) {
            const angle = -Math.PI / 2 + side * (i + 0.5) * step + time * 0.15;
            const cos = Math.cos(angle);
            const sin = Math.sin(angle);

            context.beginPath();
            context.moveTo(cx + cos * inner, cy + sin * inner);
            context.lineTo(cx + cos * (inner + length), cy + sin * (inner + length));
            context.stroke();
          }
        }
      }
    },

    destroy() {},
  };
}

const PARTICLE_COUNT = 260;
/** Extra particles a beat releases at once; beats come at most 4 a second. */
const BURST = 40;
/** How fast a beat's push dies away, per frame. */
const KICK_DECAY = 0.9;

/**
 * Points of light rising like embers. Each listens to its own part of the
 * spectrum: it grows (up to three times) and brightens with it, so the swarm
 * flickers with the music rather than all at once. Every beat kicks the whole
 * swarm upwards and outwards and lets loose a burst from the bottom.
 * Positions are kept in 0-1 so a resize does not scatter them.
 */
export function particleRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  const particles = [];
  let lastTime = null;
  let kick = 0;

  function spawn(fromBottom) {
    return {
      x: Math.random(),
      y: fromBottom ? 1.02 + Math.random() * 0.05 : Math.random(),
      speed: 0.04 + Math.random() * 0.1,
      sway: Math.random() * Math.PI * 2,
      size: 0.6 + Math.random() * 1.6,
      // Which part of the spectrum this one listens to (0 = bass, 1 = highs),
      // also where along the palette its colour sits.
      band: Math.random(),
      life: 1,
    };
  }

  for (let i = 0; i < PARTICLE_COUNT; i++) particles.push(spawn(false));

  return {
    scale: BLOB_SCALE,

    /** @param {Scene} scene */
    draw({ palette, time, bass, pulse, spectrum }) {
      const { width, height } = canvas;
      const unit = Math.min(width, height) / 200;
      // The scene's clock already runs faster with busier music.
      const dt = lastTime === null ? 0 : Math.max(0, Math.min(0.5, time - lastTime));
      lastTime = time;

      if (pulse === 1) {
        kick = 1;
        for (let i = 0; i < BURST && particles.length < PARTICLE_COUNT * 2; i++) {
          particles.push({ ...spawn(true), speed: 0.3 + Math.random() * 0.35, life: 1 });
        }
      } else {
        kick *= KICK_DECAY;
      }

      ground(context, width, height, palette, bass);
      context.globalCompositeOperation = 'lighter';

      for (let i = particles.length - 1; i >= 0; i--) {
        const p = particles[i];
        const level = spectrum[Math.min(spectrum.length - 1, Math.floor(p.band * spectrum.length))] ?? 0;

        // A beat shoots everything up and pushes it away from the middle.
        p.y -= p.speed * dt * 4 * (1 + 4 * kick);
        p.x += Math.sin(time * 1.3 + p.sway) * 0.0006 + (p.x - 0.5) * 0.01 * kick;

        if (p.y < -0.05 || p.x < -0.05 || p.x > 1.05) {
          // The extra burst particles retire; the base swarm comes back in.
          if (particles.length > PARTICLE_COUNT) particles.splice(i, 1);
          else Object.assign(p, spawn(true));
          continue;
        }

        const x = p.x * width;
        const y = p.y * height;
        const radius = p.size * unit * (1 + 2 * level + 0.5 * bass);
        const fadeIn = Math.min(1, (1.05 - p.y) * 3);
        const alpha = Math.min(0.95, (0.12 + 0.8 * level + 0.15 * kick) * p.life * fadeIn);

        const colour = along(palette, p.band);
        const glow = context.createRadialGradient(x, y, 0, x, y, radius * 3);
        glow.addColorStop(0, rgba(colour, alpha));
        glow.addColorStop(1, rgba(colour, 0));
        context.fillStyle = glow;
        context.fillRect(x - radius * 3, y - radius * 3, radius * 6, radius * 6);
      }
    },

    destroy() {
      particles.length = 0;
    },
  };
}

/** Seconds of history the waterfall holds, top to bottom. */
const WATERFALL_SECONDS = 20;

/**
 * The colour a loudness (0-1) gets in the history looks: dark when quiet,
 * through the palette, to a pale version of the first colour when loud.
 */
function heat(palette, level) {
  if (level < 0.5) return mixColour(palette[2], palette[1], level * 2);
  if (level < 0.85) return mixColour(palette[1], palette[0], (level - 0.5) / 0.35);
  return mixColour(palette[0], [235, 235, 235], (level - 0.85) / 0.6);
}

/**
 * A spectrogram: every frame a new row at the bottom, the past scrolling up
 * and off the top over WATERFALL_SECONDS. Low notes on the left, high on the
 * right. The canvas keeps its own history, so each frame is one copy and one
 * row, not a redraw.
 */
export function waterfallRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  // Fractional pixels owed to the scroll; it only moves in whole pixels so the
  // copy stays sharp.
  let owed = 0;
  let lastWidth = 0;
  let lastHeight = 0;

  return {
    scale: BLOB_SCALE,

    /** @param {Scene} scene */
    draw({ palette, dt, spectrum }) {
      const { width, height } = canvas;

      if (width !== lastWidth || height !== lastHeight) {
        // A resize wipes the canvas; start the history over on dark ground.
        context.fillStyle = `rgb(${BACKGROUND.join()})`;
        context.fillRect(0, 0, width, height);
        lastWidth = width;
        lastHeight = height;
      }

      owed += (height / WATERFALL_SECONDS) * dt;
      const shift = Math.floor(owed);
      if (shift < 1) return;
      owed -= shift;

      context.globalCompositeOperation = 'copy';
      context.drawImage(canvas, 0, -shift);
      context.globalCompositeOperation = 'source-over';

      const bands = spectrum.length;
      const cell = width / bands;

      for (let i = 0; i < bands; i++) {
        const level = spectrum[i];
        // Quiet stays nearly black, so the wall is dark behind the text.
        context.fillStyle = rgba(heat(palette, level), 0.22 + 0.78 * level);
        context.fillRect(Math.floor(i * cell), height - shift, Math.ceil(cell), shift);
      }

      // The ground under the new row, so translucent cells do not stack up
      // with whatever the copy left there.
      context.globalCompositeOperation = 'destination-over';
      context.fillStyle = `rgb(${BACKGROUND.join()})`;
      context.fillRect(0, height - shift, width, shift);
      context.globalCompositeOperation = 'source-over';
    },

    destroy() {},
  };
}

/** Lines in the range, the newest in front. */
const RIDGE_LINES = 36;
/** Seconds between two remembered lines: 36 of them span about 4 s. */
const RIDGE_INTERVAL = 0.11;

/**
 * Ridge lines: the last few seconds of the spectrum as a stack of profiles,
 * the newest at the bottom and in front, older ones higher up and fading.
 * Each profile is filled with the ground colour below its line, so nearer
 * ridges hide the ones behind them like a mountain range. The front line moves
 * live; the ones behind are fixed snapshots.
 */
export function ridgeRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  /** @type {Float32Array[]} */
  const history = [];
  let since = 0;

  return {
    scale: SPECTRUM_SCALE,

    /** @param {Scene} scene */
    draw({ palette, dt, bass, spectrum }) {
      const { width, height } = canvas;

      since += dt;
      if (since >= RIDGE_INTERVAL || history.length === 0) {
        since = 0;
        history.push(Float32Array.from(spectrum));
        if (history.length > RIDGE_LINES) history.shift();
      }

      ground(context, width, height, palette, bass);

      const lines = [...history, spectrum];
      const margin = width * 0.12;
      const span = width - 2 * margin;
      const top = height * 0.18;
      const bottom = height * 0.88;
      const amplitude = height * 0.28;
      const bands = spectrum.length;

      context.lineJoin = 'round';

      lines.forEach((line, k) => {
        // 0 = oldest (back, top), 1 = newest (front, bottom).
        const depth = k / Math.max(1, lines.length - 1);
        const base = top + (bottom - top) * depth;

        const points = [];
        for (let i = 0; i < bands; i++) {
          const x = margin + (span * i) / (bands - 1);
          // Tapered towards both ends, so each ridge rises out of the plain.
          const taper = Math.sin((Math.PI * i) / (bands - 1)) ** 0.6;
          points.push([x, base - amplitude * line[i] * taper * (0.5 + 0.5 * depth)]);
        }

        // Fill below the line with the ground, hiding the ridges behind...
        context.beginPath();
        points.forEach(([x, y], i) => (i === 0 ? context.moveTo(x, y) : context.lineTo(x, y)));
        context.lineTo(margin + span, base + height * 0.02);
        context.lineTo(margin, base + height * 0.02);
        context.closePath();
        context.fillStyle = `rgb(${BACKGROUND.join()})`;
        context.fill();

        // ...then stroke only the profile itself, not the fill's edges.
        context.beginPath();
        points.forEach(([x, y], i) => (i === 0 ? context.moveTo(x, y) : context.lineTo(x, y)));
        context.lineWidth = 1.2 + 1.8 * depth;
        context.strokeStyle = rgba(along(palette, 0.15 + 0.6 * depth), 0.3 + 0.65 * depth);
        context.stroke();
      });
    },

    destroy() {
      history.length = 0;
    },
  };
}
