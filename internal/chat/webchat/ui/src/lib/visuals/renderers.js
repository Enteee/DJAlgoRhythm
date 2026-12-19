// The big screen's first six looks (the rest live in looks/, one file each;
// looks.js lists them all). Each takes a canvas and draws one frame from a
// scene: the palette (four RGB triples, 0–255), the music levels (0–1) and a
// running clock that already includes the music's speed. All are deliberately
// dim: they sit behind text that has to be readable from across a room.

import { BACKGROUND, along, ground, mixColour, rgba, slice, vivid } from './canvas.js';
import { fragmentRenderer } from './gl.js';

const BLOB_COUNT = 5;
/** Blobs are blurred by nature, so half resolution looks the same. */
export const BLOB_SCALE = 0.5;
/** The shader is the expensive one; a third of the pixels keeps 4K smooth. */
export const SHADER_SCALE = 1 / 3;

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
 *   waveform: Float32Array | null,
 *   cover: HTMLImageElement | null,
 * }} Scene
 */

/** How many bands the spectrum looks ask for. */
export const SPECTRUM_BANDS = 64;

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

// Domain-warped fbm (the "warped noise" technique): noise whose input is
// itself displaced by noise, which reads as smoke or liquid. The bass is its
// light and colour, the mids how much it curls, the highs a fine shimmer.
//
// The bass also pumps the scale. That reads as moving towards and away from
// the wall, which some people find dizzying on a big screen; it was taken out
// once and put back on request. If it bothers anyone, ZOOM is the knob.
const SMOKE = `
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

/** The warped-noise flow, or null where WebGL is unavailable. */
export function shaderRenderer(canvas) {
  return fragmentRenderer(canvas, { source: SMOKE, scale: SHADER_SCALE });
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

/** Rows of history the waterfall keeps, and how many it adds per second. */
const WATERFALL_ROWS = 120;
const WATERFALL_ROWS_PER_SECOND = 8;
/** Where the horizon sits, as a fraction of the height. */
const WATERFALL_HORIZON = 0.22;
/** Frequency stops per row gradient; every other band is plenty for a blur. */
const WATERFALL_STOPS = 32;

/**
 * The waterfall's colour for one frequency (0 = bass, 1 = highs) at one
 * loudness: the frequency picks the hue along the palette, the loudness the
 * brightness, and the loudest parts burn white-hot.
 */
function heat(palette, position, level) {
  const base = vivid(along(palette, 0.1 + 0.75 * position));
  if (level < 0.8) return base.map((c) => c * (0.35 + 0.65 * (level / 0.8)));
  return mixColour(base, [255, 250, 240], (level - 0.8) / 0.2);
}

/**
 * A spectrogram seen in perspective: the newest row of the spectrum lies at
 * the front, wide and bright, and the last fifteen seconds recede towards a
 * horizon, narrowing and fading like a landscape. Each row is mirrored -- bass
 * in the middle, highs out to both edges -- and drawn as one smooth gradient.
 * A row written on a beat flashes, so the kicks march off into the distance.
 */
export function waterfallRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  /** @type {{levels: Float32Array, beat: number}[]} newest first */
  const rows = [];
  let owed = 0;
  let flash = 0;
  // A beat's push, decaying like the particles' kick.
  let kick = 0;

  function row(spectrum, beat) {
    const levels = new Float32Array(WATERFALL_STOPS);
    const per = spectrum.length / WATERFALL_STOPS;
    for (let i = 0; i < WATERFALL_STOPS; i++) {
      let peak = 0;
      for (let j = Math.floor(i * per); j < Math.floor((i + 1) * per); j++) peak = Math.max(peak, spectrum[j]);
      levels[i] = peak;
    }

    return { levels, beat };
  }

  return {
    scale: BLOB_SCALE,

    /** @param {Scene} scene */
    draw({ palette, dt, bass, pulse, spectrum }) {
      const { width, height } = canvas;

      if (pulse === 1) {
        flash = 1;
        kick = 1;
      } else {
        kick *= KICK_DECAY;
      }
      owed += dt * WATERFALL_ROWS_PER_SECOND;
      while (owed >= 1) {
        owed -= 1;
        rows.unshift(row(spectrum, flash));
        flash = 0;
        if (rows.length > WATERFALL_ROWS) rows.pop();
      }

      ground(context, width, height, palette, bass);
      // Rows paint over each other, nearer over farther: added together,
      // their shared edges summed into bright lines like a venetian blind.
      context.globalCompositeOperation = 'source-over';

      // The whole landscape breathes with the bass and jumps on a beat: wider,
      // and the horizon lifts a little, then both settle back.
      const swell = 1 + 0.12 * bass + 0.1 * kick;
      const horizon = height * (WATERFALL_HORIZON - 0.04 * kick);
      const front = height * 1.02;
      // Depth 0 is the front row; `owed` slides everything back smoothly
      // between two new rows instead of in steps.
      const place = (depth) => {
        const d = Math.min(1, (depth + owed) / WATERFALL_ROWS);
        const near = (1 - d) ** 2.2;
        return {
          y: horizon + (front - horizon) * near,
          half: width * (0.18 + 0.4 * near) * swell,
          fade: (1 - d) ** 0.8,
          near,
        };
      };

      for (let k = rows.length - 1; k >= 0; k--) {
        const { levels, beat } = rows[k];
        const here = place(k);
        const ahead = place(k - 1);
        // Whole pixels, edge to edge: no gap and no overlap between rows.
        const top = Math.floor(here.y);
        const thickness = Math.max(1, Math.ceil(ahead.y) - top);
        // A beat lights the near rows up most; the far ones barely notice.
        const boost = (1 + 0.6 * beat) * (1 + 0.45 * kick * here.near);

        const gradient = context.createLinearGradient(width / 2 - here.half, 0, width / 2 + here.half, 0);
        for (let i = 0; i < WATERFALL_STOPS; i++) {
          const position = i / (WATERFALL_STOPS - 1);
          const level = Math.min(1, levels[i] * boost);
          // Each row fades out towards its ends, so the narrowing rows give a
          // soft edge instead of a staircase.
          const feather = Math.min(1, (1 - position) / 0.18);
          const alpha = here.fade * feather * Math.min(1, 0.2 + 0.95 * level);
          const colour = rgba(heat(palette, position, level), alpha);
          // Mirrored: bass at the centre, highs towards both edges.
          gradient.addColorStop(0.5 + 0.5 * position, colour);
          gradient.addColorStop(0.5 - 0.5 * position, colour);
        }

        context.fillStyle = gradient;
        context.fillRect(width / 2 - here.half, top, here.half * 2, thickness);
      }

      // The front edge glows with the bass, and flares on a beat.
      context.globalCompositeOperation = 'lighter';
      const edge = context.createLinearGradient(0, front - height * 0.08, 0, front);
      edge.addColorStop(0, rgba(palette[0], 0));
      edge.addColorStop(1, rgba(palette[0], 0.15 + 0.35 * bass + 0.25 * pulse));
      context.fillStyle = edge;
      context.fillRect(0, front - height * 0.08, width, height * 0.08);
    },

    destroy() {
      rows.length = 0;
    },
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
