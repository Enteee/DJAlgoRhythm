// Finger-drawn avatars: strokes on a 256×256 grid, never pixels. The same
// format and limits as the server (internal/chat/webchat/drawing.go):
//   {"v":1,"s":[{"c":pen,"w":width,"p":[x0,y0,x1,y1,…]}]}
// Pen 0 is the person's own mark (their gradient, mark.js); the others are
// fixed colours.

export const VERSION = 1;
export const GRID = 256;
export const MAX_STROKES = 80;
export const MAX_POINTS = 2000;

/** The pens: 0 is "my mark", drawn in the person's gradient. */
// Drawn on paper (PAPER), so every pen has to read on a light ground.
export const PENS = [
  'mark',
  '#1d1d1f',
  '#e63946',
  '#f77f00',
  '#2a9d8f',
  '#3a86ff',
  '#8f5cf7',
  '#8d5b4c',
];

/** The paper a drawing sits on, everywhere it is shown. */
export const PAPER = '#f4efe4';

/** Line widths in grid units: thin and thick. */
export const WIDTHS = [5, 11];

/** Points closer than this to the last kept one are dropped while drawing. */
const MIN_STEP = 2;
/** How far a point may stray from the simplified line (grid units). */
const TOLERANCE = 1.2;

/** A point snapped onto the grid. */
export function snap(value) {
  return Math.max(0, Math.min(GRID - 1, Math.round(value)));
}

/**
 * Whether a new point is far enough from the last one to keep.
 *
 * @param {number[]} points flat x, y list
 */
export function farEnough(points, x, y) {
  if (points.length < 2) return true;
  const dx = x - points[points.length - 2];
  const dy = y - points[points.length - 1];
  return dx * dx + dy * dy >= MIN_STEP * MIN_STEP;
}

/**
 * Ramer–Douglas–Peucker over a flat x, y list: the fewest points that keep
 * the line within TOLERANCE of what was drawn.
 *
 * @param {number[]} points
 * @param {number} [tolerance]
 */
export function simplify(points, tolerance = TOLERANCE) {
  const count = points.length / 2;
  if (count <= 2) return points.slice();

  const keep = new Uint8Array(count);
  keep[0] = 1;
  keep[count - 1] = 1;
  const stack = [[0, count - 1]];

  while (stack.length > 0) {
    const [first, last] = stack.pop();
    let farthest = -1;
    let distance = tolerance;
    for (let i = first + 1; i < last; i++) {
      const d = distanceToSegment(points, i, first, last);
      if (d > distance) {
        distance = d;
        farthest = i;
      }
    }
    if (farthest !== -1) {
      keep[farthest] = 1;
      stack.push([first, farthest], [farthest, last]);
    }
  }

  const out = [];
  for (let i = 0; i < count; i++) {
    if (keep[i]) out.push(points[2 * i], points[2 * i + 1]);
  }
  return out;
}

function distanceToSegment(points, i, a, b) {
  const px = points[2 * i];
  const py = points[2 * i + 1];
  const ax = points[2 * a];
  const ay = points[2 * a + 1];
  const bx = points[2 * b];
  const by = points[2 * b + 1];
  const dx = bx - ax;
  const dy = by - ay;
  const length = dx * dx + dy * dy;
  const t = length === 0 ? 0 : Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / length));
  return Math.hypot(px - (ax + t * dx), py - (ay + t * dy));
}

/** How many points a list of strokes holds. */
export function pointCount(strokes) {
  return strokes.reduce((sum, stroke) => sum + stroke.p.length / 2, 0);
}

/** Whether a drawing keeps to the format and its limits. */
export function validate(doc) {
  if (!doc || doc.v !== VERSION || !Array.isArray(doc.s) || doc.s.length > MAX_STROKES)
    return false;
  for (const stroke of doc.s) {
    if (!Number.isInteger(stroke.c) || stroke.c < 0 || stroke.c >= PENS.length) return false;
    if (!Number.isInteger(stroke.w) || stroke.w < 0 || stroke.w >= WIDTHS.length) return false;
    if (!Array.isArray(stroke.p) || stroke.p.length < 2 || stroke.p.length % 2 !== 0) return false;
    if (!stroke.p.every((v) => Number.isInteger(v) && v >= 0 && v < GRID)) return false;
  }
  return pointCount(doc.s) <= MAX_POINTS;
}

/** A drawing to send: null for none. */
export function encode(strokes) {
  if (!strokes || strokes.length === 0) return null;
  return { v: VERSION, s: strokes.map((s) => ({ c: s.c, w: s.w, p: s.p })) };
}

/** The strokes of a drawing that came over the wire, or [] if it is not one. */
export function decode(doc) {
  return validate(doc) ? doc.s : [];
}

/**
 * An SVG path for one stroke: smooth quadratic curves through the midpoints,
 * and a dot for a single tap.
 *
 * @param {number[]} p flat x, y list
 */
export function toPath(p) {
  if (p.length === 2) return `M${p[0]} ${p[1]}h0.01`;
  if (p.length === 4) return `M${p[0]} ${p[1]}L${p[2]} ${p[3]}`;
  let d = `M${p[0]} ${p[1]}`;
  for (let i = 2; i < p.length - 2; i += 2) {
    const mx = (p[i] + p[i + 2]) / 2;
    const my = (p[i + 1] + p[i + 3]) / 2;
    d += `Q${p[i]} ${p[i + 1]} ${mx} ${my}`;
  }
  return `${d}L${p[p.length - 2]} ${p[p.length - 1]}`;
}

/** A stroke's rough length, for the draw-in animation's timing. */
export function strokeLength(p) {
  let length = 0;
  for (let i = 2; i < p.length; i += 2) length += Math.hypot(p[i] - p[i - 2], p[i + 1] - p[i - 1]);
  return Math.max(1, length);
}
