// The taste constellation's physics: a small force layout, kept free of
// Svelte and the DOM so it can be tested and reasoned about on its own.
//
// People are nodes. Each link (two people who stood behind the same song)
// is a spring, everyone pushes everyone else away, crews pull together, and
// whoever is behind the playing song drifts to the middle. People with no
// links yet float on a loose outer ring rather than crowding the centre,
// which is also a gentle hint that voting is what draws you in.
//
// The map has depth: every node has a z as well, the same forces act in all
// three dimensions, and whoever is behind the playing song is pulled towards
// the viewer. projected() turns it in 3D and draws it in perspective.
//
// What is drawn, and pulled on, is a backbone of the links (backbone()): each
// song links all its supporters, so a big party would be a hairball. The
// crews and awards come from the server, from every link.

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
/**
 * How deep the map may get either way, as a share of the smaller side: as
 * deep as the outer ring is wide, so the map is a ball, not a disc.
 */
const DEPTH_SHARE = 0.42;
/** How far towards the viewer whoever is behind the playing song is pulled, as a share of that depth. */
const GLOW_FRONT = 0.7;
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

/** A crew's color without a cover to take it from, decided by its ID so it keeps it while it lasts. */
export function crewColor(crewId) {
  return crewId ? `hsl(${CREW_HUES[hash(crewId) % CREW_HUES.length]} 75% 65%)` : 'var(--dim)';
}

/** Below this saturation (0-1) a cover colour is grey and gives no hue. */
const GREY_SATURATION = 0.2;
/** Hues closer than this, in degrees, count as one: two crews must not look alike. */
const SAME_HUE = 30;
/**
 * A crew's colour is the cover's hue, made this saturated and this light
 * (HSL percent): the background paints the same colours mostly dark and soft,
 * so the crews stand out from it on every song.
 */
const CREW_SATURATION = 80;
const CREW_LIGHTNESS = 68;

/** An RGB colour's hue in degrees, or null for a grey. */
export function hueOf([r, g, b]) {
  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  const lightness = (max + min) / 510;
  const chroma = (max - min) / 255;
  const saturation = chroma === 0 ? 0 : chroma / (1 - Math.abs(2 * lightness - 1));
  if (saturation < GREY_SATURATION) return null;

  let hue;
  if (max === r) hue = ((g - b) / (max - min)) % 6;
  else if (max === g) hue = (b - r) / (max - min) + 2;
  else hue = (r - g) / (max - min) + 4;

  return (hue * 60 + 360) % 360;
}

/** How far apart two hues are, the short way round the wheel. */
function hueDistance(a, b) {
  const d = Math.abs(a - b) % 360;

  return Math.min(d, 360 - d);
}

/**
 * `count` distinct hues for the crews, taken from a cover palette (most
 * characteristic colour first) and spread out where the cover has fewer
 * distinct hues than there are crews: each missing one goes in the middle of
 * the widest gap. A grey cover falls back to the fixed hues.
 *
 * @param {number[][]} palette [[r, g, b], ...]
 * @param {number} count
 * @returns {number[]}
 */
export function crewHues(palette, count) {
  const hues = [];
  for (const color of palette) {
    const hue = hueOf(color);
    if (hue !== null && hues.every((other) => hueDistance(hue, other) >= SAME_HUE)) hues.push(hue);
  }
  if (!hues.length) hues.push(CREW_HUES[0]);

  while (hues.length < count) {
    const sorted = [...hues].sort((a, b) => a - b);
    let widest = 0;
    let at = sorted[0];
    for (let i = 0; i < sorted.length; i++) {
      const from = sorted[i];
      const to = i + 1 < sorted.length ? sorted[i + 1] : sorted[0] + 360;
      if (to - from > widest) {
        widest = to - from;
        at = from;
      }
    }
    hues.push((at + widest / 2) % 360);
  }

  return hues.slice(0, count);
}

/**
 * Each crew's colour for this song: the cover's colours, one per crew and no
 * two alike, the same for the graph and the people list. Crews take them in
 * an order fixed by their IDs, so a crew keeps its place for the whole song.
 *
 * @param {Iterable<string>} crewIds
 * @param {number[][]} palette the cover's, as loadCover gives it
 * @returns {Map<string, string>} crew ID to CSS colour
 */
export function crewColors(crewIds, palette) {
  const ids = [...new Set(crewIds)].sort((a, b) => hash(a) - hash(b) || (a < b ? -1 : 1));
  const hues = crewHues(palette, ids.length);

  return new Map(ids.map((id, i) => [id, `hsl(${Math.round(hues[i])} ${CREW_SATURATION}% ${CREW_LIGHTNESS}%)`]));
}

/** How much bigger than the reference this drawing is, within limits. */
function scaleOf(width, height) {
  return Math.min(Math.max(Math.min(width, height) / REFERENCE_SIZE, 1), MAX_SCALE);
}

/** Where someone first appears: on a ring, at an angle their ID decides. */
export function seedPosition(id, width, height) {
  const angle = ((hash(id) % 360) * Math.PI) / 180;
  const radius = Math.min(width, height) * SEED_RADIUS;

  // On a sphere, not a ring: a second angle from the ID tilts each seed out of
  // the drawing's plane, so the map starts with as much depth as width.
  const lift = (((hash(`${id}/z`) % 180) - 90) * Math.PI) / 180;
  const depth = Math.min(width, height) * DEPTH_SHARE;

  return {
    x: width / 2 + Math.cos(angle) * Math.cos(lift) * radius,
    y: height / 2 + Math.sin(angle) * Math.cos(lift) * radius,
    z: Math.sin(lift) * depth * SEED_RADIUS * 2,
  };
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
  let z = 0;
  for (const node of nodes) {
    x += node.x;
    y += node.y;
    z += node.z;
  }

  return { x: x / nodes.length, y: y / nodes.length, z: z / nodes.length };
}

/** Pushes every pair apart. */
function repel(nodes, scale) {
  for (let i = 0; i < nodes.length; i++) {
    for (let j = i + 1; j < nodes.length; j++) {
      const a = nodes[i];
      const b = nodes[j];
      let dx = b.x - a.x;
      let dy = b.y - a.y;
      let dz = b.z - a.z;
      // Two nodes on the same spot still need a direction to part in.
      if (dx === 0 && dy === 0 && dz === 0) dx = (hash(a.id + b.id) % 2) - 0.5;

      const distance = Math.max(Math.hypot(dx, dy, dz), MIN_DISTANCE);
      const force = (REPULSION * scale * scale) / (distance * distance);
      dx /= distance;
      dy /= distance;
      dz /= distance;
      a.fx -= dx * force;
      a.fy -= dy * force;
      a.fz -= dz * force;
      b.fx += dx * force;
      b.fy += dy * force;
      b.fz += dz * force;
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
    const dz = b.z - a.z;
    const distance = Math.max(Math.hypot(dx, dy, dz), MIN_DISTANCE);
    const force = SPRING * weight * (distance - rest);
    a.fx += (dx / distance) * force;
    a.fy += (dy / distance) * force;
    a.fz += (dz / distance) * force;
    b.fx -= (dx / distance) * force;
    b.fy -= (dy / distance) * force;
    b.fz -= (dz / distance) * force;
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
      node.fz += (centre.z - node.z) * CREW_PULL;
    }
  }
}

/** The middle for the linked and the glowing, the outer ring for the rest. */
function anchor(nodes, linked, width, height) {
  const cx = width / 2;
  const cy = height / 2;
  const ring = Math.min(width, height) * RING_RADIUS;
  const front = Math.min(width, height) * DEPTH_SHARE * GLOW_FRONT;

  for (const node of nodes) {
    if (node.glow) {
      // The middle, and towards the viewer: the current song in the foreground.
      node.fx += (cx - node.x) * GLOW_PULL;
      node.fy += (cy - node.y) * GLOW_PULL;
      node.fz += (front - node.z) * GLOW_PULL;
    } else if (linked.has(node.id)) {
      node.fx += (cx - node.x) * CENTRE_PULL;
      node.fy += (cy - node.y) * CENTRE_PULL;
      node.fz -= node.z * CENTRE_PULL;
    } else {
      // The outer ring is a shell: the unlinked float round the map in all
      // three dimensions, which is most of what gives it depth.
      const dx = node.x - cx;
      const dy = node.y - cy;
      const dz = node.z;
      const radius = Math.max(Math.hypot(dx, dy, dz), 1);
      const pull = (ring - radius) * RING_PULL;
      node.fx += (dx / radius) * pull;
      node.fy += (dy / radius) * pull;
      node.fz += (dz / radius) * pull;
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
    // Nodes from before the map had depth start on its middle plane.
    node.z ??= 0;
    node.vz ??= 0;
    node.fx = 0;
    node.fy = 0;
    node.fz = 0;
  }

  const scale = scaleOf(width, height);
  repel(nodes, scale);
  springs(byId, edges, scale);
  crewPull(nodes);
  anchor(nodes, linked, width, height);

  const depth = Math.min(width, height) * DEPTH_SHARE;
  let moved = 0;
  for (const node of nodes) {
    node.vx = (node.vx + node.fx) * DAMPING;
    node.vy = (node.vy + node.fy) * DAMPING;
    node.vz = (node.vz + node.fz) * DAMPING;

    const speed = Math.hypot(node.vx, node.vy, node.vz);
    if (speed > MAX_SPEED * scale) {
      node.vx *= (MAX_SPEED * scale) / speed;
      node.vy *= (MAX_SPEED * scale) / speed;
      node.vz *= (MAX_SPEED * scale) / speed;
    }

    node.x = Math.min(Math.max(node.x + node.vx, MARGIN_X), Math.max(width - MARGIN_X, MARGIN_X));
    node.y = Math.min(Math.max(node.y + node.vy, MARGIN_TOP), Math.max(height - MARGIN_BOTTOM, MARGIN_TOP));
    node.z = Math.min(Math.max(node.z + node.vz, -depth), depth);
    moved += Math.hypot(node.vx, node.vy, node.vz);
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

/** How far the camera is from the middle, in reaches of the map: nearer exaggerates the depth. */
const CAMERA = 2.8;
/** The nearest the camera may get to anything, in reaches, so nothing flies past it. */
const NEAREST = 0.6;
/** How far, in radians, the map leans towards the viewer, so its depth reads as depth. */
const TILT = 0.45;
/** How far the lean sways back and forth as the map turns. */
const TILT_SWAY = 0.15;

/**
 * How far the map reaches from the middle of the drawing, in all three
 * dimensions: the furthest node, or a floor so a tiny map is not blown up.
 * projected() sets its camera by this, so the perspective fits the map
 * however compact it is.
 *
 * @param {Array<{x: number, y: number, z?: number}>} nodes
 * @param {number} width
 * @param {number} height
 */
export function reachOf(nodes, width, height) {
  let reach = Math.min(width, height) * 0.15;
  for (const node of nodes) {
    reach = Math.max(reach, Math.hypot(node.x - width / 2, node.y - height / 2, node.z ?? 0));
  }

  return reach;
}

/**
 * Where a node is drawn when the map is turned by angle (radians) about its
 * vertical axis, leaning towards the viewer and seen in perspective from a
 * camera CAMERA reaches away. Distances keep their true proportions in all
 * three dimensions; whoever would still leave the drawing is held at its
 * edge. `depth` is the perspective scale (about 0.7 at the back of the map to
 * 1.6 at its front) to size and dim the node by; `zoom` brings the camera
 * closer, for the kick. Names stay upright, since only positions turn.
 *
 * @param {{x: number, y: number, z?: number}} node
 * @param {number} angle
 * @param {number} width
 * @param {number} height
 * @param {number} [zoom]
 * @param {number} [reach] from reachOf; defaults to the deepest the map may get
 */
export function projected(node, angle, width, height, zoom = 1, reach = Math.min(width, height) * DEPTH_SHARE) {
  const cx = width / 2;
  const cy = height / 2;
  const dx = node.x - cx;
  const dy = node.y - cy;
  const dz = node.z ?? 0;

  // The turn, about the vertical axis.
  const cos = Math.cos(angle);
  const sin = Math.sin(angle);
  const x1 = dx * cos + dz * sin;
  const z1 = dz * cos - dx * sin;

  // The lean, swaying with the turn (a function of the angle, so it never jumps).
  const tilt = TILT + TILT_SWAY * Math.sin(angle);
  const y2 = dy * Math.cos(tilt) - z1 * Math.sin(tilt);
  const z2 = dy * Math.sin(tilt) + z1 * Math.cos(tilt);

  const camera = CAMERA * reach;
  const depth = (zoom * camera) / Math.max(camera - z2, NEAREST * reach);
  const x = cx + x1 * depth;
  const y = cy + y2 * depth;

  return {
    ...node,
    x: Math.min(Math.max(x, MARGIN_X), Math.max(width - MARGIN_X, MARGIN_X)),
    y: Math.min(Math.max(y, MARGIN_TOP), Math.max(height - MARGIN_BOTTOM, MARGIN_TOP)),
    depth,
  };
}

/** How many links each person keeps in the drawn backbone, beyond the ones that keep them connected. */
export const BACKBONE_PER_PERSON = 4;

/**
 * The links worth drawing: a backbone that keeps the graph readable however
 * big the party gets. Every song links all its supporters, so twenty fans of
 * one song make 190 links, and the strong ones drown.
 *
 * First the strongest links that keep everyone connected (a maximum spanning
 * forest: nobody with a link becomes an island, and separate groups stay
 * separate); then the strongest of the rest while both ends have fewer than
 * perPerson; and every link `keep` asks for, whatever the budget. Ties go by
 * key, so the result does not flicker between equal links or depend on the
 * input's order. Returned in the input's order, for stable drawing.
 *
 * @template {{a: string, b: string, weight: number}} E
 * @param {E[]} edges
 * @param {number} perPerson
 * @param {(edge: E) => boolean} [keep]
 * @returns {E[]}
 */
export function backbone(edges, perPerson, keep = () => false) {
  const sorted = [...edges].sort((x, y) => {
    if (y.weight !== x.weight) return y.weight - x.weight;
    const kx = edgeKey(x.a, x.b);
    const ky = edgeKey(y.a, y.b);
    return kx < ky ? -1 : kx > ky ? 1 : 0;
  });

  // Union-find over the people, for the forest.
  const parent = new Map();
  const find = (id) => {
    let root = id;
    while (parent.has(root) && parent.get(root) !== root) root = parent.get(root);
    // Path compression: point everyone on the way straight at the root.
    while (id !== root) {
      const next = parent.get(id) ?? root;
      parent.set(id, root);
      id = next;
    }
    parent.set(root, root);
    return root;
  };

  const kept = new Set();
  const degree = new Map();
  const take = (edge) => {
    kept.add(edge);
    degree.set(edge.a, (degree.get(edge.a) ?? 0) + 1);
    degree.set(edge.b, (degree.get(edge.b) ?? 0) + 1);
  };

  for (const edge of sorted) {
    const ra = find(edge.a);
    const rb = find(edge.b);
    if (ra === rb) continue;
    parent.set(ra, rb);
    take(edge);
  }

  for (const edge of sorted) {
    if (kept.has(edge)) continue;
    if (keep(edge) || ((degree.get(edge.a) ?? 0) < perPerson && (degree.get(edge.b) ?? 0) < perPerson)) take(edge);
  }

  return edges.filter((edge) => kept.has(edge));
}

/** How much weaker, in songs, a link must get between two maps to count as hit by a downvote. */
export const SHUDDER_DROP = 0.3;

/**
 * The links a downvote cut or shook between two taste maps.
 *
 * A downvote takes its song's strength off the downvoter's links to the
 * song's supporters (disagree, taste_graph.go), so a link built on one
 * upvote is gone and a stronger one gets weaker. Links also fade out with
 * time, quietly; what tells the two apart is a downvote that is new in this
 * map, by one end of the link, on a song the other end stood behind. Only
 * links that existed are reported: a downvote never draws anything between
 * two people on its own. The first map has no "before" and reports nothing.
 *
 * @param {{edges: Array<{a: string, b: string, weight: number}>, songs: Array<{trackId: string, supporters?: string[], downvoters?: string[]}>} | null} previous
 * @param {{edges: Array<{a: string, b: string, weight: number}>, songs: Array<{trackId: string, supporters?: string[], downvoters?: string[]}>}} current
 * @returns {Array<{a: string, b: string, trackId: string, kind: 'cut' | 'shudder'}>}
 */
export function dislikes(previous, current) {
  if (!previous) return [];

  // Who voted which song down since the previous map.
  const before = new Map(previous.songs.map((song) => [song.trackId, new Set(song.downvoters ?? [])]));
  const fresh = [];
  for (const song of current.songs) {
    const known = before.get(song.trackId) ?? new Set();
    for (const voter of song.downvoters ?? []) {
      if (!known.has(voter)) fresh.push({ voter, song });
    }
  }
  if (!fresh.length) return [];

  /** The new downvote by one end of a–b on a song the other end stood behind, if any. */
  const causeOf = (a, b) =>
    fresh.find(
      ({ voter, song }) =>
        (voter === a && (song.supporters ?? []).includes(b)) || (voter === b && (song.supporters ?? []).includes(a)),
    );

  const now = new Map(current.edges.map((edge) => [edgeKey(edge.a, edge.b), edge]));
  const out = [];
  for (const edge of previous.edges) {
    const after = now.get(edgeKey(edge.a, edge.b));
    const kind = !after ? 'cut' : edge.weight - after.weight >= SHUDDER_DROP ? 'shudder' : null;
    if (!kind) continue;

    const cause = causeOf(edge.a, edge.b);
    if (cause) out.push({ a: edge.a, b: edge.b, trackId: cause.song.trackId, kind });
  }

  return out;
}

/** The room one person gets on screen (px, √ of area per person) at which they are drawn at size 1. */
export const FIT_SPACING = 340;
/** How small and how large people get: a crowded wall stays readable, an empty one not cartoonish. */
export const FIT_MIN = 0.45;
export const FIT_MAX = 3;

/**
 * How big everyone's dot, drawing and name are drawn: by the room each
 * person has, so a big screen with few guests draws them large and a small
 * one with a crowd draws them small enough not to pile up.
 *
 * @param {number} width
 * @param {number} height
 * @param {number} count how many people are on the wall
 */
export function fitScale(width, height, count) {
  if (!(width > 0) || !(height > 0)) return 1;
  const spacing = Math.sqrt((width * height) / Math.max(1, count));
  return Math.min(FIT_MAX, Math.max(FIT_MIN, spacing / FIT_SPACING));
}
