// Paints the taste constellation on one canvas.
//
// It used to be an SVG of a thousand elements, rewritten every frame as the
// wall turned; with a hundred guests the browser spent most of each frame
// laying that out. Here everything that does not change from frame to frame
// is drawn once into a small bitmap (a sprite) and only placed each frame:
// someone's drawing. Links, the cut snap and the cards (a song's cover) are
// drawn live. The wall shows no names, of people or crews: people are their
// dot and their drawing, crews their colour.
//
// Constellation.svelte works out what is where (the physics, the turn, the
// fades) and hands a plain scene to draw() once per frame.

import { decode, GRID, PAPER, PENS, strokeLength, toPath, WIDTHS } from '../drawing.js';
import { markColor } from '../mark.js';
import { easeOut, toCss } from './paint.js';

/** CSS strings of the colours drawn, made once per colour rather than per link per frame. */
const cssStrings = new Map();
function cssOf(color) {
  const key = ((color[0] & 255) << 24) ^ ((color[1] & 255) << 16) ^ ((color[2] & 255) << 8) ^ Math.round(color[3] * 255);
  let css = cssStrings.get(key);
  if (!css) {
    css = toCss(color);
    if (cssStrings.size > 4096) cssStrings.clear();
    cssStrings.set(key, css);
  }
  return css;
}

/** A song card's corners and edge, as shares of its side; its 👎 badge too. */
const COVER_ROUND = 0.14;
const COVER_EDGE = 0.05;
const BADGE = 0.6;
/** The sizes someone's drawing is kept at as a bitmap: the next one up from how big it is drawn. */
const AVATAR_SIZES = [32, 64, 128, 256];
/** Seconds the draw-in spends per grid unit of line, and at most overall (as Avatar.svelte). */
const DRAW_PER_UNIT = 0.004;
const DRAW_MAX = 3;
/** How many sprites of each kind are kept before the oldest go. */
const SPRITES_KEPT = 2000;

/**
 * A Map that forgets its oldest entries past a size. First in, first out:
 * moving an entry on every use cost more, a few hundred times a frame, than
 * remaking the odd sprite that goes too early.
 */
class SpriteCache {
  constructor(limit) {
    this.limit = limit;
    this.map = new Map();
  }

  get(key, make) {
    let value = this.map.get(key);
    if (value) return value;
    value = make();
    this.map.set(key, value);
    if (this.map.size > this.limit) {
      const oldest = this.map.keys().next().value;
      release(this.map.get(oldest));
      this.map.delete(oldest);
    }
    return value;
  }

  clear() {
    for (const value of this.map.values()) release(value);
    this.map.clear();
  }
}

/** Frees a sprite's bitmap on the GPU. */
function release(value) {
  (value?.sprite ?? value)?.close?.();
}

/** A canvas of a size, offscreen, to paint a sprite on. */
function surface(width, height) {
  const w = Math.max(1, Math.ceil(width));
  const h = Math.max(1, Math.ceil(height));
  if (typeof OffscreenCanvas !== 'undefined') return new OffscreenCanvas(w, h);
  const canvas = document.createElement('canvas');
  canvas.width = w;
  canvas.height = h;
  return canvas;
}

/**
 * A painted sprite as an ImageBitmap: it goes to the GPU once and is only
 * referenced after that. Drawing a canvas every frame instead made the
 * browser snapshot it and send its pixels again, a couple of hundred times a
 * frame, which kept the GPU process busy all the time.
 */
function finish(canvas) {
  return canvas.transferToImageBitmap ? canvas.transferToImageBitmap() : canvas;
}

/** When each stroke of a drawing starts and how long it takes, as Avatar.svelte draws it in. */
export function drawInTiming(strokes) {
  const lengths = strokes.map((s) => strokeLength(s.p));
  const total = lengths.reduce((a, b) => a + b, 0) * DRAW_PER_UNIT;
  const scale = total > DRAW_MAX ? DRAW_MAX / total : 1;
  let at = 0;
  return lengths.map((length) => {
    const duration = Math.max(0.05, length * DRAW_PER_UNIT * scale);
    const start = at;
    at += length * DRAW_PER_UNIT * scale;
    return { start, duration, length };
  });
}

/**
 * Draws a drawing into ctx at 0..size, all of it or (progressSeconds) as far
 * as the draw-in has got.
 */
function paintDrawing(ctx, strokes, userId, name, size, progressSeconds = Infinity) {
  const unit = size / GRID;
  ctx.save();
  ctx.beginPath();
  ctx.arc(size / 2, size / 2, size / 2, 0, 2 * Math.PI);

  if (!strokes.length) {
    // An unreadable drawing: the initial on their colour, as Avatar.svelte does.
    ctx.fillStyle = markColor(userId || '');
    ctx.fill();
    ctx.fillStyle = '#10131a';
    ctx.font = `800 ${(140 / GRID) * size}px ${fontFamily()}`;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.fillText((name.trim()[0] ?? '?').toUpperCase(), size / 2, size / 2);
    ctx.restore();
    return;
  }

  ctx.clip();
  ctx.fillStyle = PAPER;
  ctx.fillRect(0, 0, size, size);
  ctx.scale(unit, unit);
  ctx.lineCap = 'round';
  ctx.lineJoin = 'round';

  const timing = progressSeconds === Infinity ? null : drawInTiming(strokes);
  const mark = markColor(userId || '');
  strokes.forEach((stroke, index) => {
    let shown = 1;
    if (timing) {
      const { start, duration, length } = timing[index];
      shown = easeOut(Math.min(1, Math.max(0, (progressSeconds - start) / duration)));
      if (shown <= 0) return;
      if (shown < 1) {
        // A little longer than the curve, so it ends whole.
        const dash = length * 1.05 + 1;
        ctx.setLineDash([dash, dash]);
        ctx.lineDashOffset = dash * (1 - shown);
      }
    }
    ctx.strokeStyle = stroke.c === 0 ? mark : PENS[stroke.c];
    ctx.lineWidth = WIDTHS[stroke.w];
    ctx.stroke(new Path2D(toPath(stroke.p)));
    ctx.setLineDash([]);
  });
  ctx.restore();
}

let family = '';
/** The page's font stack, read once. */
function fontFamily() {
  if (!family) family = getComputedStyle(document.body).fontFamily || 'sans-serif';
  return family;
}

let rem = 0;
/** One rem in px, read once. */
export function remPx() {
  if (!rem) rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  return rem;
}

/**
 * Creates the painter for a canvas.
 *
 * @param {HTMLCanvasElement} canvas
 */
export function createPainter(canvas) {
  const ctx = canvas.getContext('2d');
  const avatars = new SpriteCache(SPRITES_KEPT);
  /** @type {Map<string, HTMLImageElement>} */
  const covers = new Map();
  let dpr = 1;

  /**
   * Someone's drawing as a bitmap, made once per drawing and size: shrinking
   * a big one to a dot's size every frame cost more than drawing it.
   */
  function avatarSprite(key, drawing, userId, name, pixels) {
    const size = AVATAR_SIZES.find((candidate) => candidate >= pixels) ?? AVATAR_SIZES.at(-1);
    return avatars.get(`${key}|${size}`, () => {
      const sprite = surface(size, size);
      paintDrawing(sprite.getContext('2d'), decode(drawing), userId, name, size);
      return finish(sprite);
    });
  }

  /** A cover image, loading; null until it has. */
  function coverImage(path) {
    let image = covers.get(path);
    if (!image) {
      image = new Image();
      image.decoding = 'async';
      image.src = path;
      covers.set(path, image);
    }
    return image.complete && image.naturalWidth ? image : null;
  }

  /** Sets the transform to local coordinates at (x, y), scaled. */
  function place(inset, x, y, scale) {
    ctx.setTransform(dpr * scale, 0, 0, dpr * scale, (inset + x) * dpr, (inset + y) * dpr);
  }

  /**
   * A song card: the cover alone, centred on a link's middle and turned
   * along it (`angle`), `size` px across; a 👎 at its corner for a link a
   * dislike cut.
   */
  function drawCard(inset, card) {
    // No room between the two dots: no card (cardBetween).
    if (!card.artPath || !(card.size >= 2)) return;
    const side = card.size;
    const half = side / 2;
    const round = side * COVER_ROUND;
    place(inset, card.x, card.y, 1);
    ctx.rotate(card.angle ?? 0);
    ctx.globalAlpha = card.alpha;
    const image = coverImage(card.artPath);
    if (image) {
      ctx.save();
      ctx.beginPath();
      ctx.roundRect(-half, -half, side, side, round);
      ctx.clip();
      // "slice": cover the square, cropping the middle.
      const crop = Math.min(image.naturalWidth, image.naturalHeight);
      ctx.drawImage(
        image,
        (image.naturalWidth - crop) / 2,
        (image.naturalHeight - crop) / 2,
        crop,
        crop,
        -half,
        -half,
        side,
        side,
      );
      ctx.restore();
    }
    ctx.beginPath();
    ctx.roundRect(-half, -half, side, side, round);
    ctx.strokeStyle = 'rgba(255, 255, 255, 0.7)';
    ctx.lineWidth = Math.max(1, side * COVER_EDGE);
    ctx.stroke();

    if (card.badge) {
      ctx.font = `${Math.round(side * BADGE)}px ${fontFamily()}`;
      ctx.textAlign = 'center';
      ctx.textBaseline = 'middle';
      ctx.fillText(card.badge, half, half);
    }
  }

  /**
   * A line `w1` wide at one end and `w2` at the other, with round ends: a
   * link seen in perspective, thick at the end nearer the camera. One fill,
   * so its overlaps are not drawn twice through a link's alpha.
   */
  function taper(x1, y1, w1, x2, y2, w2) {
    const length = Math.hypot(x2 - x1, y2 - y1) || 1;
    const nx = -(y2 - y1) / length;
    const ny = (x2 - x1) / length;
    const h1 = w1 / 2;
    const h2 = w2 / 2;
    ctx.beginPath();
    ctx.moveTo(x1 + nx * h1, y1 + ny * h1);
    ctx.lineTo(x2 + nx * h2, y2 + ny * h2);
    ctx.lineTo(x2 - nx * h2, y2 - ny * h2);
    ctx.lineTo(x1 - nx * h1, y1 - ny * h1);
    ctx.closePath();
    // The body winds anticlockwise on screen whichever way the link runs;
    // the ends must too (nonzero), or they cut holes in it.
    ctx.moveTo(x1 + h1, y1);
    ctx.arc(x1, y1, h1, 2 * Math.PI, 0, true);
    ctx.moveTo(x2 + h2, y2);
    ctx.arc(x2, y2, h2, 2 * Math.PI, 0, true);
    ctx.fill('nonzero');
  }

  /** One person: their glow, dot and drawing. */
  function drawPerson(inset, person, now, accent) {
    place(inset, person.x, person.y, person.scale);
    ctx.globalAlpha = person.alpha;

    // Their dance (dance.js): the body turns, leans and squashes. The hops
    // and steps (dx, dy) are already in x and y, so the links meet the dancer.
    const pose = person.pose;
    if (pose) {
      ctx.save();
      ctx.rotate(pose.tilt);
      ctx.scale(pose.sx, pose.sy);
    }

    if (person.glow !== null) {
      // The drop-shadow glow, its blur pulsing between 6 and 12 px.
      // A drop-shadow's falloff, roughly: half strength at the dot's edge,
      // gone about two blurs out.
      const blur = 6 + 6 * person.glow;
      const outer = person.r + 2 * blur;
      const glow = ctx.createRadialGradient(0, 0, person.r, 0, 0, outer);
      glow.addColorStop(0, accent.replace(/[\d.]+\)$/, '0.55)'));
      glow.addColorStop(0.35, accent.replace(/[\d.]+\)$/, '0.22)'));
      glow.addColorStop(1, accent.replace(/[\d.]+\)$/, '0)'));
      ctx.fillStyle = glow;
      ctx.beginPath();
      ctx.arc(0, 0, outer, 0, 2 * Math.PI);
      ctx.fill();
    }

    ctx.fillStyle = person.fill;
    ctx.beginPath();
    ctx.arc(0, 0, person.r, 0, 2 * Math.PI);
    ctx.fill();

    if (person.avatar) {
      const size = 2 * (person.r - 2);
      const { key, drawing, started } = person.avatar;
      const elapsed = started === null ? Infinity : (now - started) / 1000;
      if (elapsed < DRAW_MAX + 0.2) {
        // Drawing itself in: live, until it is whole.
        ctx.save();
        ctx.translate(-size / 2, -size / 2);
        paintDrawing(ctx, decode(drawing), person.id, person.name, size, elapsed);
        ctx.restore();
      } else {
        const sprite = avatarSprite(key, drawing, person.id, person.name, size * person.scale * dpr);
        ctx.drawImage(sprite, -size / 2, -size / 2, size, size);
      }
    }
    if (pose) ctx.restore();
  }

  return {
    /** Sizes the canvas to the viewport at the screen's density (capped at 2). */
    resize(width, height, density) {
      dpr = Math.min(2, density || 1);
      canvas.width = Math.max(1, Math.round(width * dpr));
      canvas.height = Math.max(1, Math.round(height * dpr));
      // Sprites made at the old density would be blurry or wasteful.
      avatars.clear();
    },

    /** Paints one frame of the scene. */
    draw(scene) {
      ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.globalAlpha = 1;
      ctx.clearRect(0, 0, canvas.width, canvas.height);
      const { inset, now } = scene;

      // The links, each followed by the card of the song that made it.
      ctx.lineCap = 'round';
      for (const link of scene.links) {
        ctx.setTransform(dpr, 0, 0, dpr, inset * dpr, inset * dpr);
        ctx.globalAlpha = link.alpha;
        ctx.fillStyle = cssOf(link.color);
        taper(link.x1, link.y1, link.width1, link.x2, link.y2, link.width2);
        if (link.card) drawCard(inset, link.card);
      }

      // Cut links snapping back, with the song that cut them.
      for (const cut of scene.cuts) {
        if (cut.snap) {
          ctx.setTransform(dpr, 0, 0, dpr, inset * dpr, inset * dpr);
          ctx.save();
          ctx.shadowColor = '#ff3b3b';
          ctx.shadowBlur = 6 * dpr;
          ctx.strokeStyle = '#ff5a5a';
          ctx.lineWidth = 5;
          ctx.globalAlpha = cut.snap.alpha;
          for (const [x1, y1, x2, y2] of cut.snap.lines) {
            ctx.beginPath();
            ctx.moveTo(x1, y1);
            ctx.lineTo(x2, y2);
            ctx.stroke();
          }
          ctx.restore();
        }
        if (cut.card) drawCard(inset, cut.card);
      }

      // People, back to front.
      for (const person of scene.people) drawPerson(inset, person, now, scene.accent);

      ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.globalAlpha = 1;
    },
  };
}
