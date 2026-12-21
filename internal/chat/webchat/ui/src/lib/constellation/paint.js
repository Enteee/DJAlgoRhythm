// The pure parts of drawing the taste constellation on a canvas: colours and
// their transitions, fades in and out, the flash and shudder of a link, how a
// name's runs (emoji, name, badge) line up, and the geometry of the gradient
// a name is written in. Kept free of the canvas so they can be tested.

/** A colour as [r, g, b, a], channels 0-255 and alpha 0-1. */

/**
 * Parses the CSS colours the graph uses: #rgb/#rrggbb, rgb()/rgba() (comma or
 * space syntax, with / alpha) and hsl() (space syntax as crewColors makes).
 *
 * @param {string} css
 * @returns {number[]}
 */
export function parseColor(css) {
  const text = css.trim();
  if (text.startsWith('#')) {
    const hex = text.slice(1);
    const full = hex.length === 3 ? [...hex].map((c) => c + c).join('') : hex;
    return [0, 2, 4].map((i) => parseInt(full.slice(i, i + 2), 16)).concat([1]);
  }

  const match = /^(rgba?|hsla?)\(([^)]*)\)$/.exec(text);
  if (!match) return [255, 255, 255, 1];
  const parts = match[2].split(/[\s,/]+/).filter(Boolean);
  const alpha = parts[3] === undefined ? 1 : parsePart(parts[3], 1);

  if (match[1].startsWith('rgb')) {
    return [parsePart(parts[0], 255), parsePart(parts[1], 255), parsePart(parts[2], 255), alpha];
  }
  return [...hslToRgb(parseFloat(parts[0]), parsePart(parts[1], 1), parsePart(parts[2], 1)), alpha];
}

/** A number or a percentage, as a fraction of scale when it is one. */
function parsePart(part, scale) {
  return part.endsWith('%') ? (parseFloat(part) / 100) * scale : parseFloat(part);
}

/** HSL (h in degrees, s and l 0-1) to [r, g, b] 0-255. */
function hslToRgb(h, s, l) {
  const k = (n) => (n + h / 30) % 12;
  const a = s * Math.min(l, 1 - l);
  const f = (n) => l - a * Math.max(-1, Math.min(k(n) - 3, Math.min(9 - k(n), 1)));
  return [f(0) * 255, f(8) * 255, f(4) * 255];
}

/** A colour back to CSS. */
export function toCss([r, g, b, a]) {
  return `rgba(${Math.round(r)}, ${Math.round(g)}, ${Math.round(b)}, ${+a.toFixed(3)})`;
}

/** The colour t of the way from a to b. */
export function mixColor(a, b, t) {
  return a.map((v, i) => v + (b[i] - v) * t);
}

/**
 * How far to move towards a target this frame, for a CSS transition of
 * `seconds`: an exponential approach that is most of the way there after
 * that long, independent of the frame rate.
 */
export function approach(dt, seconds) {
  if (seconds <= 0) return 1;
  return 1 - Math.exp((-3 * dt) / seconds);
}

/** CSS ease-in-out, near enough. */
export function easeInOut(t) {
  return t < 0.5 ? 2 * t * t : 1 - (-2 * t + 2) ** 2 / 2;
}

/** CSS ease-out, near enough. */
export function easeOut(t) {
  return 1 - (1 - t) ** 2;
}

/**
 * A new link's colour while it flashes: from its own colour to the accent
 * and back, once a second, three times (the SVG's `flash 1s ease-in-out 3`).
 */
export function flashColor(base, accent, elapsedMs) {
  if (elapsedMs < 0 || elapsedMs >= 3000) return base;
  const t = (elapsedMs % 1000) / 1000;
  const towards = easeInOut(t <= 0.5 ? t * 2 : 2 - t * 2);
  return mixColor(base, accent, towards);
}

/**
 * A weakened link's red flicker over 0.8 s (the SVG's `shudder`): red, faint
 * red, red, faint red, then back to its own colour. Null once it is over.
 */
export function shudderColor(base, elapsedMs) {
  const red = [255, 90, 90, 1];
  const faint = [255, 90, 90, 0.4];
  const t = elapsedMs / 800;
  if (t < 0 || t >= 1) return null;
  const keys = [
    [0, red],
    [0.2, faint],
    [0.4, red],
    [0.6, faint],
    [1, base],
  ];
  for (let i = 1; i < keys.length; i++) {
    if (t <= keys[i][0]) {
      const [t0, c0] = keys[i - 1];
      const [t1, c1] = keys[i];
      return mixColor(c0, c1, easeOut((t - t0) / (t1 - t0)));
    }
  }
  return base;
}

/**
 * Fades things in as they appear and out after they go, keeping the last
 * version of what went so it can still be drawn: names, crew labels, song
 * cards. Linear, like svelte's fade.
 */
export class Fader {
  /** @param {number} ms how long a fade takes; 0 for none */
  constructor(ms) {
    this.ms = ms;
    /** @type {Map<string, {alpha: number, item: any}>} */
    this.entries = new Map();
  }

  /**
   * Takes the items present now (key → item) and returns everything to draw
   * with its alpha, departing ones included.
   *
   * @param {Map<string, any>} present
   * @param {number} dtMs
   * @returns {Array<{key: string, item: any, alpha: number}>}
   */
  update(present, dtMs) {
    const step = this.ms > 0 ? dtMs / this.ms : 1;
    for (const [key, item] of present) {
      const entry = this.entries.get(key);
      if (entry) {
        entry.item = item;
        entry.alpha = Math.min(1, entry.alpha + step);
      } else {
        this.entries.set(key, { item, alpha: Math.min(1, step) });
      }
    }

    const out = [];
    for (const [key, entry] of this.entries) {
      if (!present.has(key)) {
        entry.alpha -= step;
        if (entry.alpha <= 0) {
          this.entries.delete(key);
          continue;
        }
      }
      out.push({ key, item: entry.item, alpha: entry.alpha });
    }
    return out;
  }
}
