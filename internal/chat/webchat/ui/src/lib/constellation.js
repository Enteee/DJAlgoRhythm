// The taste constellation's physics: a small force layout, kept free of
// Svelte and the DOM so it can be tested and reasoned about on its own.
//
// People are nodes. Each link (two people who stood behind the same song)
// is a spring, everyone pushes everyone else away, crews pull together, and
// whoever is behind the playing song drifts to the middle. People with no
// links yet float on a loose outer ring rather than crowding the centre,
// which is also a gentle hint that voting is what draws you in.

/** Pairwise push at the reference size; larger spreads the map out. */
const REPULSION = 2600;
/** Spring stiffness per link, scaled by how many songs it stands for. */
const SPRING = 0.02;
/** Strongest weight that still stiffens a spring; beyond it links stay alike. */
const MAX_SPRING_WEIGHT = 3;
/** A link's resting length in pixels at the reference size, shortened as it grows heavier. */
const REST_LENGTH = 85;
const REST_SHRINK = 0.25;
/** Pull towards the middle for everyone linked. */
const CENTRE_PULL = 0.003;
/** Pull towards the middle for whoever is behind the playing song. */
const GLOW_PULL = 0.03;
/** Pull towards a crew's centre for its members. */
const CREW_PULL = 0.015;
/** Pull towards the outer ring for whoever has no link. */
const RING_PULL = 0.02;
/** The outer ring's radius as a share of the smaller side. */
const RING_RADIUS = 0.42;
/** Where new people appear, as a share of the smaller side. */
const SEED_RADIUS = 0.3;
/** Velocity kept per step. */
const DAMPING = 0.82;
/** Fastest a node may move in one step, so a new link does not fling it. */
const MAX_SPEED = 12;
/** Closest two nodes are treated as being, so the push stays finite. */
const MIN_DISTANCE = 8;
/**
 * The smaller side the constants above are tuned for. A bigger drawing
 * scales distances (and the push with their square) up to MAX_SCALE times,
 * so the same map fills a small panel and a whole column alike.
 */
const REFERENCE_SIZE = 220;
const MAX_SCALE = 3;
/** Crew colors: distinct on a dark wall, all well away from the accent green. */
const CREW_HUES = [330, 205, 40, 275, 10, 230, 300, 55];
/** Below this total speed the layout counts as settled. */
export const SETTLED = 0.05;
/** Free space kept at the sides for a name under its dot. */
export const MARGIN_X = 60;
export const MARGIN_TOP = 14;
export const MARGIN_BOTTOM = 36;

/** A link's key, the same whichever way round its two ends are named. */
export function edgeKey(a, b) {
  return a < b ? `${a}\n${b}` : `${b}\n${a}`;
}

/** A stable number from a string, so a reload puts people where they were. */
export function hash(text) {
  let value = 0;
  for (const char of text) value = (value * 31 + char.codePointAt(0)) | 0;

  return Math.abs(value);
}

/** A crew's color, decided by its ID so it keeps it while it lasts. */
export function crewColor(crewId) {
  return crewId ? `hsl(${CREW_HUES[hash(crewId) % CREW_HUES.length]} 75% 65%)` : 'var(--dim)';
}

/** How much bigger than the reference this drawing is, within limits. */
function scaleOf(width, height) {
  return Math.min(Math.max(Math.min(width, height) / REFERENCE_SIZE, 1), MAX_SCALE);
}

/** Where someone first appears: on a ring, at an angle their ID decides. */
export function seedPosition(id, width, height) {
  const angle = ((hash(id) % 360) * Math.PI) / 180;
  const radius = Math.min(width, height) * SEED_RADIUS;

  return { x: width / 2 + Math.cos(angle) * radius, y: height / 2 + Math.sin(angle) * radius };
}

/**
 * The links that are new in next compared with previous, by key.
 *
 * @param {Array<{a: string, b: string}>} previous
 * @param {Array<{a: string, b: string}>} next
 */
export function newEdges(previous, next) {
  const known = new Set(previous.map((edge) => edgeKey(edge.a, edge.b)));

  return next.filter((edge) => !known.has(edgeKey(edge.a, edge.b)));
}

/** The average position of the given nodes, or null for none. */
function centroid(nodes) {
  if (nodes.length === 0) return null;

  let x = 0;
  let y = 0;
  for (const node of nodes) {
    x += node.x;
    y += node.y;
  }

  return { x: x / nodes.length, y: y / nodes.length };
}

/** Pushes every pair apart. */
function repel(nodes, scale) {
  for (let i = 0; i < nodes.length; i++) {
    for (let j = i + 1; j < nodes.length; j++) {
      const a = nodes[i];
      const b = nodes[j];
      let dx = b.x - a.x;
      let dy = b.y - a.y;
      // Two nodes on the same spot still need a direction to part in.
      if (dx === 0 && dy === 0) dx = (hash(a.id + b.id) % 2) - 0.5;

      const distance = Math.max(Math.hypot(dx, dy), MIN_DISTANCE);
      const force = (REPULSION * scale * scale) / (distance * distance);
      dx /= distance;
      dy /= distance;
      a.fx -= dx * force;
      a.fy -= dy * force;
      b.fx += dx * force;
      b.fy += dy * force;
    }
  }
}

/** Pulls linked nodes towards their link's resting length. */
function springs(byId, edges, scale) {
  for (const edge of edges) {
    const a = byId.get(edge.a);
    const b = byId.get(edge.b);
    if (!a || !b) continue;

    const weight = Math.min(edge.weight, MAX_SPRING_WEIGHT);
    const rest = (REST_LENGTH * scale) / (1 + REST_SHRINK * (weight - 1));
    const dx = b.x - a.x;
    const dy = b.y - a.y;
    const distance = Math.max(Math.hypot(dx, dy), MIN_DISTANCE);
    const force = SPRING * weight * (distance - rest);
    a.fx += (dx / distance) * force;
    a.fy += (dy / distance) * force;
    b.fx -= (dx / distance) * force;
    b.fy -= (dy / distance) * force;
  }
}

/** Pulls each crew's members towards the crew's own centre. */
function crewPull(nodes) {
  const crews = new Map();
  for (const node of nodes) {
    if (!node.crew) continue;
    if (!crews.has(node.crew)) crews.set(node.crew, []);
    crews.get(node.crew).push(node);
  }

  for (const members of crews.values()) {
    const centre = centroid(members);
    for (const node of members) {
      node.fx += (centre.x - node.x) * CREW_PULL;
      node.fy += (centre.y - node.y) * CREW_PULL;
    }
  }
}

/** The middle for the linked and the glowing, the outer ring for the rest. */
function anchor(nodes, linked, width, height) {
  const cx = width / 2;
  const cy = height / 2;
  const ring = Math.min(width, height) * RING_RADIUS;

  for (const node of nodes) {
    if (node.glow) {
      node.fx += (cx - node.x) * GLOW_PULL;
      node.fy += (cy - node.y) * GLOW_PULL;
    } else if (linked.has(node.id)) {
      node.fx += (cx - node.x) * CENTRE_PULL;
      node.fy += (cy - node.y) * CENTRE_PULL;
    } else {
      const dx = node.x - cx;
      const dy = node.y - cy;
      const radius = Math.max(Math.hypot(dx, dy), 1);
      const pull = (ring - radius) * RING_PULL;
      node.fx += (dx / radius) * pull;
      node.fy += (dy / radius) * pull;
    }
  }
}

/**
 * Advances the layout by one step, moving the nodes in place, and returns
 * how much moved in total; below SETTLED it can stop.
 *
 * @param {Array<{id: string, x: number, y: number, vx: number, vy: number, crew?: string, glow?: boolean}>} nodes
 * @param {Array<{a: string, b: string, weight: number}>} edges only links between the given nodes count
 * @param {number} width
 * @param {number} height
 */
export function step(nodes, edges, width, height) {
  const byId = new Map(nodes.map((node) => [node.id, node]));
  const linked = new Set();
  for (const edge of edges) {
    if (byId.has(edge.a) && byId.has(edge.b)) {
      linked.add(edge.a);
      linked.add(edge.b);
    }
  }

  for (const node of nodes) {
    node.fx = 0;
    node.fy = 0;
  }

  const scale = scaleOf(width, height);
  repel(nodes, scale);
  springs(byId, edges, scale);
  crewPull(nodes);
  anchor(nodes, linked, width, height);

  let moved = 0;
  for (const node of nodes) {
    node.vx = (node.vx + node.fx) * DAMPING;
    node.vy = (node.vy + node.fy) * DAMPING;

    const speed = Math.hypot(node.vx, node.vy);
    if (speed > MAX_SPEED * scale) {
      node.vx *= (MAX_SPEED * scale) / speed;
      node.vy *= (MAX_SPEED * scale) / speed;
    }

    node.x = Math.min(Math.max(node.x + node.vx, MARGIN_X), Math.max(width - MARGIN_X, MARGIN_X));
    node.y = Math.min(Math.max(node.y + node.vy, MARGIN_TOP), Math.max(height - MARGIN_BOTTOM, MARGIN_TOP));
    moved += Math.hypot(node.vx, node.vy);
  }

  return moved;
}

/** Runs the layout until it settles or maxSteps pass, for when nothing may move. */
export function settle(nodes, edges, width, height, maxSteps = 400) {
  for (let i = 0; i < maxSteps; i++) {
    if (step(nodes, edges, width, height) < SETTLED) return i + 1;
  }

  return maxSteps;
}

/** How far above a crew's highest member its name sits. */
const CREW_LABEL_LIFT = 14;

/**
 * Where a crew's name goes: centred over its members, just above the highest
 * of them, so it never sits on a dot or a name. Null with fewer than two of
 * them shown.
 */
export function crewLabelAt(nodes, members) {
  const ids = new Set(members);
  const shown = nodes.filter((node) => ids.has(node.id));
  if (shown.length < 2) return null;

  const top = Math.min(...shown.map((node) => node.y));

  return { x: centroid(shown).x, y: Math.max(top - CREW_LABEL_LIFT, MARGIN_TOP / 2) };
}

/**
 * Where a node is drawn when the whole map is turned by angle (radians)
 * about the middle. The turn is elliptical, in the drawing's own
 * proportions, so on a wide screen people sweep along its width instead of
 * off its top and bottom; whoever would still leave the drawing is held at
 * its edge. Names stay upright, since only positions turn.
 */
export function turned(node, angle, width, height) {
  const rx = width / 2;
  const ry = height / 2;
  const nx = (node.x - rx) / rx;
  const ny = (node.y - ry) / ry;
  const cos = Math.cos(angle);
  const sin = Math.sin(angle);
  const x = rx + (nx * cos - ny * sin) * rx;
  const y = ry + (nx * sin + ny * cos) * ry;

  return {
    ...node,
    x: Math.min(Math.max(x, MARGIN_X), Math.max(width - MARGIN_X, MARGIN_X)),
    y: Math.min(Math.max(y, MARGIN_TOP), Math.max(height - MARGIN_BOTTOM, MARGIN_TOP)),
  };
}
