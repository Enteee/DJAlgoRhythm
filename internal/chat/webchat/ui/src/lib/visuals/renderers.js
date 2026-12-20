// The big screen's first six looks (the rest live in looks/, one file each;
// looks.js lists them all). Each takes a canvas and draws one frame from a
// scene: the palette (four RGB triples, 0–255), the music levels (0–1) and a
// running clock that already includes the music's speed. All are deliberately
// dim: they sit behind text that has to be readable from across a room.

import { BACKGROUND, along, ground, rgba, slice, vivid } from './canvas.js';
import { fragmentRenderer } from './gl.js';
import { kickLevel } from './kick.js';
import { surge } from './energy.js';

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
 *   energy?: number,
 * }} Scene
 *
 * dt and time already run at the mood's pace, and the levels and pulse are
 * already as strong as the mood lets them be (energy.js); energy itself, 0-1,
 * is there for a look that wants to change its character with the mood.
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
        // Only the blob's own square: beyond its radius the gradient is
        // transparent, and filling the whole canvas five times cost real fill.
        context.fillRect(x - radius, y - radius, radius * 2, radius * 2);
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

  let kick = 0;
  let spin = 0;

  return {
    scale: SPECTRUM_SCALE,

    /** @param {Scene} scene */
    draw({ palette, time, dt, bass, pulse, spectrum, energy }) {
      const { width, height } = canvas;
      const wild = surge(energy);
      kick = kickLevel(kick, pulse, dt);
      // At full energy a kick throws the ring round as well as out.
      spin += dt * (0.15 + wild * (0.5 + 3 * kick));
      const size = Math.min(width, height);
      const cx = width / 2;
      const cy = height / 2;
      const inner = size * (0.24 + 0.03 * bass + wild * 0.07 * kick);
      const reach = size * (0.2 + 0.22 * wild);
      const bands = spectrum.length;
      const step = Math.PI / bands;
      const barWidth = Math.max(1, ((2 * Math.PI * inner) / (2 * bands)) * (0.6 + 0.3 * wild));

      ground(context, width, height, palette, bass);
      context.globalCompositeOperation = 'lighter';
      context.lineCap = 'round';

      // The flash of a hit, at full energy only.
      if (wild > 0 && kick > 0.05) {
        context.fillStyle = rgba(along(palette, 0.3), 0.18 * wild * kick);
        context.fillRect(0, 0, width, height);
      }

      // Two passes: a wide faint one for glow, a narrow bright one on top;
      // at full energy a second ring beyond, its bars pointing inwards.
      const rings = [[inner, 1]];
      if (wild > 0) rings.push([inner + reach * 2.1, -wild]);
      for (const [base, direction] of rings) {
        for (const [extra, alpha] of [
          [barWidth * 2.5, 0.12 + 0.1 * wild],
          [0, 0.55 + 0.1 * pulse + 0.3 * wild * kick],
        ]) {
          context.lineWidth = barWidth + extra;

          for (let i = 0; i < bands; i++) {
            const length = reach * (0.04 + spectrum[i] * (1 + wild * kick)) * direction;
            context.strokeStyle = rgba(along(palette, i / bands + wild * time * 0.1), alpha * Math.abs(direction));

            // Both mirrored bars in one stroke: the strokes are the cost.
            context.beginPath();
            for (const side of [1, -1]) {
              const angle = -Math.PI / 2 + side * (i + 0.5) * step + spin * (direction > 0 ? 1 : -1);
              const cos = Math.cos(angle);
              const sin = Math.sin(angle);

              context.moveTo(cx + cos * base, cy + sin * base);
              context.lineTo(cx + cos * (base + length), cy + sin * (base + length));
            }
            context.stroke();
          }
        }
      }
    },

    destroy() {},
  };
}

const PARTICLE_COUNT = 260;
/** How many colours along the palette the particles' glows come in, and their size. */
const PARTICLE_COLOURS = 32;
const GLOW_PX = 64;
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
  // One glow per step along the palette, drawn scaled and faded per
  // particle: a radial gradient made for each of 260 particles every frame
  // cost more than the rest of the look. Remade when the palette moves.
  const glows = new Array(PARTICLE_COLOURS).fill(null);
  let glowsFor = '';

  /** The glow sprites for this palette, remade only when it changed. */
  function glowSprites(palette) {
    const key = palette.map((colour) => colour.map(Math.round).join()).join(';');
    if (key === glowsFor) return glows;
    glowsFor = key;
    for (let i = 0; i < PARTICLE_COLOURS; i++) {
      const sprite = glows[i] ?? new OffscreenCanvas(GLOW_PX, GLOW_PX);
      const g = sprite.getContext('2d');
      g.clearRect(0, 0, GLOW_PX, GLOW_PX);
      const colour = along(palette, i / (PARTICLE_COLOURS - 1));
      const gradient = g.createRadialGradient(GLOW_PX / 2, GLOW_PX / 2, 0, GLOW_PX / 2, GLOW_PX / 2, GLOW_PX / 2);
      gradient.addColorStop(0, rgba(colour, 1));
      gradient.addColorStop(1, rgba(colour, 0));
      g.fillStyle = gradient;
      g.fillRect(0, 0, GLOW_PX, GLOW_PX);
      glows[i] = sprite;
    }
    return glows;
  }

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
    draw({ palette, time, bass, pulse, beat, spectrum }) {
      const { width, height } = canvas;
      const unit = Math.min(width, height) / 200;
      // The scene's clock already runs faster with busier music.
      const dt = lastTime === null ? 0 : Math.max(0, Math.min(0.5, time - lastTime));
      lastTime = time;

      // The beat itself: the pulse is scaled by the mood, so it only reaches
      // 1 at full energy.
      if (beat) {
        kick = Math.max(pulse, 0.3);
        for (let i = 0; i < BURST && particles.length < PARTICLE_COUNT * 2; i++) {
          particles.push({ ...spawn(true), speed: 0.3 + Math.random() * 0.35, life: 1 });
        }
      } else {
        kick *= KICK_DECAY;
      }

      ground(context, width, height, palette, bass);
      context.globalCompositeOperation = 'lighter';
      const sprites = glowSprites(palette);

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

        context.globalAlpha = alpha;
        context.drawImage(
          sprites[Math.round(p.band * (PARTICLE_COLOURS - 1))],
          x - radius * 3,
          y - radius * 3,
          radius * 6,
          radius * 6,
        );
      }
      context.globalAlpha = 1;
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

  // The rows' colours go into a small texture, one column per gradient stop
  // (mirrored: bass in the middle column), three pixels tall per row so that
  // drawing its middle pixel never blends with the next row. Each row is then
  // drawn stretched to its width in the perspective, and the browser's
  // smoothing blends between stops the way the gradient did. Building 120
  // gradients of 64 stops from colour strings every frame cost more than the
  // rest of the screen.
  const columns = 2 * WATERFALL_STOPS - 1;
  const texture = new OffscreenCanvas(columns, WATERFALL_ROWS * 3);
  const paint = texture.getContext('2d');
  const pixels = paint.createImageData(columns, WATERFALL_ROWS * 3);
  const bases = Array.from({ length: WATERFALL_STOPS }, () => [0, 0, 0]);
  /** How each stop fades out towards the row's ends. */
  const feathers = Array.from({ length: WATERFALL_STOPS }, (_, i) => Math.min(1, (1 - i / (WATERFALL_STOPS - 1)) / 0.18));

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

  /** Writes row k's colours, as heat() makes them, into the texture. */
  function paintRow(k, levels, boost, fade) {
    const data = pixels.data;
    for (let i = 0; i < WATERFALL_STOPS; i++) {
      const level = Math.min(1, levels[i] * boost);
      const base = bases[i];
      let r;
      let g;
      let b;
      if (level < 0.8) {
        const dim = 0.35 + 0.65 * (level / 0.8);
        r = base[0] * dim;
        g = base[1] * dim;
        b = base[2] * dim;
      } else {
        const hot = (level - 0.8) / 0.2;
        r = base[0] + (255 - base[0]) * hot;
        g = base[1] + (250 - base[1]) * hot;
        b = base[2] + (240 - base[2]) * hot;
      }
      const a = 255 * fade * feathers[i] * Math.min(1, 0.2 + 0.95 * level);
      // Mirrored: stop i sits i columns either side of the middle.
      for (const column of i === 0 ? [WATERFALL_STOPS - 1] : [WATERFALL_STOPS - 1 - i, WATERFALL_STOPS - 1 + i]) {
        for (let line = 0; line < 3; line++) {
          const at = ((k * 3 + line) * columns + column) * 4;
          data[at] = r;
          data[at + 1] = g;
          data[at + 2] = b;
          data[at + 3] = a;
        }
      }
    }
  }

  return {
    scale: BLOB_SCALE,

    /** @param {Scene} scene */
    draw({ palette, dt, bass, pulse, beat, spectrum }) {
      const { width, height } = canvas;

      if (beat) {
        flash = Math.max(pulse, 0.3);
        kick = flash;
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

      // The frequency picks the hue along the palette, the same for every row.
      for (let i = 0; i < WATERFALL_STOPS; i++) {
        const colour = vivid(along(palette, 0.1 + 0.75 * (i / (WATERFALL_STOPS - 1))));
        bases[i][0] = colour[0];
        bases[i][1] = colour[1];
        bases[i][2] = colour[2];
      }

      const places = rows.map((_, k) => place(k));
      for (let k = 0; k < rows.length; k++) {
        // A beat lights the near rows up most; the far ones barely notice.
        const boost = (1 + 0.6 * rows[k].beat) * (1 + 0.45 * kick * places[k].near);
        paintRow(k, rows[k].levels, boost, places[k].fade);
      }
      if (rows.length) paint.putImageData(pixels, 0, 0, 0, 0, columns, rows.length * 3);

      context.imageSmoothingEnabled = true;
      for (let k = rows.length - 1; k >= 0; k--) {
        const here = places[k];
        const ahead = place(k - 1);
        // Whole pixels, edge to edge: no gap and no overlap between rows.
        const top = Math.floor(here.y);
        const thickness = Math.max(1, Math.ceil(ahead.y) - top);
        // From the first stop's middle to the last's, the gradient's ends.
        context.drawImage(texture, 0.5, k * 3 + 1, columns - 1, 1, width / 2 - here.half, top, here.half * 2, thickness);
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
