// Paints the taste constellation on one canvas.
//
// It used to be an SVG of a thousand elements, rewritten every frame as the
// wall turned; with a hundred guests the browser spent most of each frame
// laying that out. Here everything that does not change from frame to frame
// is drawn once into a small bitmap (a sprite) and only placed each frame:
// someone's drawing, their name with its halo and emoji, a crew's name, a
// song's title. Links, the cut snap and the cards are drawn live.
//
// Constellation.svelte works out what is where (the physics, the turn, the
// fades) and hands a plain scene to draw() once per frame.

import { decode, GRID, PAPER, PENS, strokeLength, toPath, WIDTHS } from '../drawing.js';
import { markOf } from '../mark.js';
import { boxGradientLine, easeOut, toCss } from './paint.js';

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

/** A new link's cover: this big (local px), this far above its title, this rounded. */
const COVER_SIZE = 44;
const COVER_GAP = 26;
const COVER_ROUND = 6;
/** The sizes someone's drawing is kept at as a bitmap: the next one up from how big it is drawn. */
const AVATAR_SIZES = [32, 64, 128, 256];
/** Seconds the draw-in spends per grid unit of line, and at most overall (as Avatar.svelte). */
const DRAW_PER_UNIT = 0.004;
const DRAW_MAX = 3;
/** How many sprites of each kind are kept before the oldest go. */
const SPRITES_KEPT = 2000;
/** A name's halo, in local px, and its dark edge. */
const HALO_WIDTH = 7;
const HALO_ALPHA = 0.7;
const NAME_EDGE = 1.5;
/** A badge or label emoji's size beside a name. */
const EMOJI_SCALE = 0.7;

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

/** The resolution a sprite drawn at scale is made at: the next of 0.5, 1, 2, 4 times the screen's. */
function resolutionFor(scale, dpr) {
  const bucket = scale <= 0.5 ? 0.5 : scale <= 1 ? 1 : scale <= 2 ? 2 : 4;
  return bucket * dpr;
}

/** The person's mark as a canvas gradient over a square of side `size` (the SVG's userSpaceOnUse). */
function markGradient(ctx, userId, size) {
  const mark = markOf(userId || '');
  const a = ((mark.angle - 90) * Math.PI) / 180;
  const ux = Math.cos(a) * (size / 2);
  const uy = Math.sin(a) * (size / 2);
  const gradient = ctx.createLinearGradient(size / 2 - ux, size / 2 - uy, size / 2 + ux, size / 2 + uy);
  gradient.addColorStop(0, mark.from);
  gradient.addColorStop(1, mark.to);
  return gradient;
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
    // An unreadable drawing: the initial on their mark, as Avatar.svelte does.
    ctx.fillStyle = markGradient(ctx, userId, size);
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
  const mark = markGradient(ctx, userId, GRID);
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
  const labels = new SpriteCache(SPRITES_KEPT);
  const crews = new SpriteCache(64);
  const titles = new SpriteCache(64);
  /** @type {Map<string, HTMLImageElement>} */
  const covers = new Map();
  let dpr = 1;

  /** Measures text in a font, for laying out runs. */
  function measure(font, text) {
    ctx.font = font;
    return ctx.measureText(text).width;
  }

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

  /**
   * A name as a bitmap: the halo in the crew's colour and the name in the
   * person's mark with a dark edge, anchored (ax, ay) at the start of the
   * text on its baseline. The emoji beside it are sprites of their own
   * (emojiSprite), so their turns every few seconds remake nothing here.
   */
  function nameSprite(label, resolution) {
    const key = `${label.name}|${label.halo}|${label.weight}|${label.size}|${label.from}|${label.to}|${label.angle}|${resolution}`;
    return labels.get(key, () => {
      const font = `${label.weight} ${label.size}px ${fontFamily()}`;
      const textWidth = measure(font, label.name);
      const pad = HALO_WIDTH / 2 + 2;
      const ascent = label.size * 1.0;
      const descent = label.size * 0.35;
      const width = textWidth + 2 * pad;
      const height = ascent + descent + 2 * pad;
      const sprite = surface(width * resolution, height * resolution);
      const s = sprite.getContext('2d');
      s.scale(resolution, resolution);
      s.translate(pad, pad + ascent);
      s.textBaseline = 'alphabetic';
      s.lineJoin = 'round';
      s.font = font;
      if (label.halo) {
        s.globalAlpha = HALO_ALPHA;
        s.strokeStyle = label.halo;
        s.lineWidth = HALO_WIDTH;
        s.strokeText(label.name, 0, 0);
        s.globalAlpha = 1;
      }
      const box = boxGradientLine(0, -ascent * 0.92, textWidth, ascent * 0.92 + descent * 0.7, label.angle);
      const gradient = s.createLinearGradient(box.x0, box.y0, box.x1, box.y1);
      gradient.addColorStop(0, label.from);
      gradient.addColorStop(1, label.to);
      s.strokeStyle = 'rgba(0, 0, 0, 0.7)';
      s.lineWidth = NAME_EDGE;
      s.strokeText(label.name, 0, 0);
      s.fillStyle = gradient;
      s.fillText(label.name, 0, 0);
      return { sprite: finish(sprite), ax: pad, ay: pad + ascent, width, height, textWidth };
    });
  }

  /**
   * An emoji run beside a name ("🎂 " before it, " ⭐" after it) in white,
   * anchored at the start of the run on its baseline, with how far it
   * advances.
   */
  function emojiSprite(text, size, weight, resolution) {
    const key = `${text}|${size}|${weight}|${resolution}`;
    return labels.get(key, () => {
      const font = `${weight} ${size}px ${fontFamily()}`;
      const advance = measure(font, text);
      const pad = 2;
      const ascent = size * 1.1;
      const width = advance + 2 * pad;
      const height = ascent + size * 0.4 + 2 * pad;
      const sprite = surface(width * resolution, height * resolution);
      const s = sprite.getContext('2d');
      s.scale(resolution, resolution);
      s.font = font;
      s.fillStyle = '#fff';
      s.textBaseline = 'alphabetic';
      s.fillText(text, pad, pad + ascent);
      return { sprite: finish(sprite), ax: pad, ay: pad + ascent, width, height, advance };
    });
  }

  /** A crew's name: large, italic, faint in the crew's colour over a dark edge, centred. */
  function crewSprite(text, color) {
    const key = `${text}|${color}`;
    return crews.get(key, () => {
      const size = 2 * remPx();
      const font = `italic 800 ${size}px ${fontFamily()}`;
      const spacing = 0.04 * size;
      const width = measure(font, text) + spacing * [...text].length + 8;
      const height = size * 1.5;
      const sprite = surface(width * dpr, height * dpr);
      const s = sprite.getContext('2d');
      s.scale(dpr, dpr);
      s.font = font;
      if ('letterSpacing' in s) s.letterSpacing = `${spacing}px`;
      s.textAlign = 'center';
      s.textBaseline = 'middle';
      s.lineJoin = 'round';
      s.strokeStyle = 'rgba(0, 0, 0, 0.35)';
      s.lineWidth = 4;
      s.strokeText(text, width / 2, height / 2);
      s.globalAlpha = 0.45;
      s.fillStyle = color;
      s.fillText(text, width / 2, height / 2);
      return { sprite: finish(sprite), width, height };
    });
  }

  /** A song's title under its cover: italic white over a dark edge, an upright emoji before it. */
  function titleSprite(title, prefix) {
    const key = `${prefix}|${title}`;
    return titles.get(key, () => {
      const size = remPx();
      const italic = `italic ${size}px ${fontFamily()}`;
      const upright = `${size}px ${fontFamily()}`;
      const prefixWidth = prefix ? measure(upright, prefix) : 0;
      const textWidth = measure(italic, title);
      const width = prefixWidth + textWidth + 8;
      const height = size * 1.6;
      const baseline = size * 1.15;
      const sprite = surface(width * 2 * dpr, height * 2 * dpr);
      const s = sprite.getContext('2d');
      s.scale(2 * dpr, 2 * dpr);
      s.lineJoin = 'round';
      s.strokeStyle = 'rgba(0, 0, 0, 0.7)';
      s.lineWidth = 3;
      s.fillStyle = '#fff';
      const x = 4;
      if (prefix) {
        s.font = upright;
        s.strokeText(prefix, x, baseline);
        s.fillText(prefix, x, baseline);
      }
      s.font = italic;
      s.strokeText(title, x + prefixWidth, baseline);
      s.fillText(title, x + prefixWidth, baseline);
      return { sprite: finish(sprite), width, height, baseline, resolution: 2 * dpr };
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

  /** A song card: the cover above its title, at a link's middle. */
  function drawCard(inset, card) {
    place(inset, card.x, card.y, card.scale);
    ctx.globalAlpha = card.alpha;
    if (card.artPath) {
      const image = coverImage(card.artPath);
      const left = -COVER_SIZE / 2;
      const top = -COVER_SIZE - COVER_GAP;
      if (image) {
        ctx.save();
        ctx.beginPath();
        ctx.roundRect(left, top, COVER_SIZE, COVER_SIZE, COVER_ROUND);
        ctx.clip();
        // "slice": cover the square, cropping the middle.
        const side = Math.min(image.naturalWidth, image.naturalHeight);
        ctx.drawImage(
          image,
          (image.naturalWidth - side) / 2,
          (image.naturalHeight - side) / 2,
          side,
          side,
          left,
          top,
          COVER_SIZE,
          COVER_SIZE,
        );
        ctx.restore();
      }
      ctx.beginPath();
      ctx.roundRect(left, top, COVER_SIZE, COVER_SIZE, COVER_ROUND);
      ctx.strokeStyle = 'rgba(255, 255, 255, 0.7)';
      ctx.lineWidth = 1.5;
      ctx.stroke();
    }
    const title = titleSprite(card.title, card.prefix);
    ctx.drawImage(title.sprite, -title.width / 2, -6 - title.baseline, title.width, title.height);
  }

  /** One person: their glow, dot, drawing and name. */
  function drawPerson(inset, person, now, accent) {
    place(inset, person.x, person.y, person.scale);
    ctx.globalAlpha = person.alpha;

    // Their dance (dance.js): the body turns, leans and squashes, and the
    // name turns round the dot's centre on its own (nameTurn). The hops and
    // steps (dx, dy) are already in x and y, so the links meet the dancer.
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
    if (pose) {
      ctx.restore();
      if (pose.nameTurn) ctx.rotate(pose.nameTurn);
    }

    if (person.label) {
      // The emoji, the name and the badge, centred together on the dot.
      const { label } = person;
      const resolution = resolutionFor(person.scale, dpr);
      const emoji = label.size * EMOJI_SCALE;
      const name = nameSprite(label, resolution);
      const before = label.before ? emojiSprite(`${label.before} `, emoji, label.weight, resolution) : null;
      const after = label.after ? emojiSprite(` ${label.after}`, emoji, label.weight, resolution) : null;
      let x = -((before?.advance ?? 0) + name.textWidth + (after?.advance ?? 0)) / 2;
      ctx.globalAlpha = person.alpha * label.alpha;
      for (const run of [before, name, after]) {
        if (!run) continue;
        ctx.drawImage(run.sprite, x - run.ax, label.y - run.ay, run.width, run.height);
        x += run.advance ?? run.textWidth;
      }
    }
  }

  return {
    /** Sizes the canvas to the viewport at the screen's density (capped at 2). */
    resize(width, height, density) {
      dpr = Math.min(2, density || 1);
      canvas.width = Math.max(1, Math.round(width * dpr));
      canvas.height = Math.max(1, Math.round(height * dpr));
      // Sprites made at the old density would be blurry or wasteful.
      avatars.clear();
      labels.clear();
      crews.clear();
      titles.clear();
    },

    /** Paints one frame of the scene. */
    draw(scene) {
      ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.globalAlpha = 1;
      ctx.clearRect(0, 0, canvas.width, canvas.height);
      const { inset, now } = scene;

      // Crew names first: a watermark behind everything.
      for (const label of scene.crewLabels) {
        const sprite = crewSprite(label.text, label.color);
        place(inset, label.x, label.y, 1);
        ctx.globalAlpha = label.alpha;
        ctx.drawImage(sprite.sprite, -sprite.width / 2, -sprite.height / 2, sprite.width, sprite.height);
      }

      // The links, each followed by the card of the song that made it.
      ctx.lineCap = 'round';
      for (const link of scene.links) {
        ctx.setTransform(dpr, 0, 0, dpr, inset * dpr, inset * dpr);
        ctx.globalAlpha = link.alpha;
        ctx.strokeStyle = cssOf(link.color);
        ctx.lineWidth = link.width;
        ctx.beginPath();
        ctx.moveTo(link.x1, link.y1);
        ctx.lineTo(link.x2, link.y2);
        ctx.stroke();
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
