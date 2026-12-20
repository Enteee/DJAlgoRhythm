// The taste constellation's physics: a small force layout, kept free of
// Svelte and the DOM so it can be tested and reasoned about on its own.
//
// People are nodes. Each link (two people who stood behind the same song)
// is a spring, everyone pushes everyone else away, crews pull together, and
// the map is drawn out towards the edges of the screen, so it uses the whole
// wall rather than a knot in its middle. People with links spread across it
// in their groups; people with no links yet float along its border, which is
// also a gentle hint that voting is what draws you in.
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
/**
 * Beyond this many resting link lengths two people stop pushing each other.
 * Spread out along the border, the far push was the only force left and
 * kept everyone creeping round it long after the map looked settled.
 */
const REPEL_RANGE = 3;
/** Spring stiffness per link, scaled by how many songs it stands for. */
const SPRING = 0.02;
/** Strongest weight that still stiffens a spring; beyond it links stay alike. */
const MAX_SPRING_WEIGHT = 3;
/** A link's resting length in pixels at the reference size, shortened as it grows heavier. */
const REST_LENGTH = 85;
const REST_SHRINK = 0.25;
/**
 * Pull outwards, towards an ellipse the shape of the screen, for everyone
 * linked: their springs keep each group together, this spreads the groups
 * across the wall. BORDER_LINKED is that ellipse's size, a share of the way
 * from the middle to the edges.
 */
const BORDER_PULL = 0.008;
const BORDER_LINKED = 0.75;
/**
 * Pull towards the camera for the playing song's group (node.front: its
 * supporters and the requester's crew), in the camera's own frame, so they
 * stay in front as the map turns; and how close, as a share of the map's
 * depth. The requester themself is closer still (REQUESTER_FRONT).
 */
const GLOW_PULL = 0.03;
const GROUP_FRONT = 0.55;
/**
 * The requester's group floats round them, by physics of its own: nothing
 * outside the group pulls or pushes its members (their links to the rest
 * of the room drew them out to the border, off to one side of the
 * requester), and each is drawn to its own slot, evenly spaced on a ring
 * round the requester in the camera's plane. The ring is this far out (a
 * share of the map's height from its middle to its edge, wider by the
 * screen's shape), held this firmly, and turns this much slower than the
 * map, so the group drifts round the requester as the wall turns.
 */
const ORBIT_RADIUS = 0.42;
const ORBIT_PULL = 0.02;
const ORBIT_DRIFT = 0.5;
/** How close to the camera the playing song's requester is held, as a share of the map's depth. */
const REQUESTER_FRONT = 0.85;
/** Pull towards a crew's centre for its members. */
const CREW_PULL = 0.015;
/** Pull towards the border for whoever has no link, and how far out that border is. */
const RING_PULL = 0.02;
const RING_RADIUS = 0.95;
/** Where new people appear, as a share of the way from the middle to the edges. */
const SEED_RADIUS = 0.6;
/** Velocity kept per step. */
const DAMPING = 0.82;
/** Fastest a node may move in one step, so a new link does not fling it. */
const MAX_SPEED = 12;
/** Closest two nodes are treated as being, so the push stays finite. */
const MIN_DISTANCE = 8;
/**
 * The room per person (px, the square root of the drawing's area shared out)
 * the constants above are tuned for. More room scales distances (and the
 * push with their square) up to MAX_SCALE times, so a few guests spread over
 * a whole wall and a crowd packs closer.
 */
const REFERENCE_SPACING = 180;
const MAX_SCALE = 6;
/** Crew colors: distinct on a dark wall, all well away from the accent green. */
const CREW_HUES = [330, 205, 40, 275, 10, 230, 300, 55];
/** Below this speed per person the layout counts as settled. */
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
function scaleOf(width, height, count) {
  const spacing = Math.sqrt((width * height) / Math.max(1, count));
  return Math.min(Math.max(spacing / REFERENCE_SPACING, 1), MAX_SCALE);
}

/**
 * How far the map reaches from the middle of the drawing along each axis:
 * to its sides, short of the margins kept for names, and as deep as it is
 * wide, so turning it does not squeeze it into the middle.
 */
function extentOf(width, height) {
  const x = Math.max(width / 2 - MARGIN_X, 1);
  const y = Math.max(height / 2 - (MARGIN_TOP + MARGIN_BOTTOM) / 2, 1);

  return { x, y, z: x };
}

/** Where someone first appears: on a ring, at an angle their ID decides. */
export function seedPosition(id, width, height) {
  const angle = ((hash(id) % 360) * Math.PI) / 180;
  const extent = extentOf(width, height);

  // On an ellipsoid the shape of the drawing, not a ring: a second angle from
  // the ID tilts each seed out of its plane, so the map starts as deep as wide.
  const lift = (((hash(`${id}/z`) % 180) - 90) * Math.PI) / 180;

  return {
    x: width / 2 + Math.cos(angle) * Math.cos(lift) * extent.x * SEED_RADIUS,
    y: height / 2 + Math.sin(angle) * Math.cos(lift) * extent.y * SEED_RADIUS,
    z: Math.sin(lift) * extent.z * SEED_RADIUS,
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
  // Pairs out of range are skipped on the squared distance, before any root:
  // with a hundred guests most pairs are, and this runs every frame.
  const range = REPEL_RANGE * REST_LENGTH * scale;
  const rangeSquared = range * range;
  for (let i = 0; i < nodes.length; i++) {
    const a = nodes[i];
    for (let j = i + 1; j < nodes.length; j++) {
      const b = nodes[j];
      let dx = b.x - a.x;
      let dy = b.y - a.y;
      let dz = b.z - a.z;
      const squared = dx * dx + dy * dy + dz * dz;
      if (squared > rangeSquared) continue;
      // Two nodes on the same spot still need a direction to part in.
      if (squared === 0) dx = (hash(a.id + b.id) % 2) - 0.5;

      const distance = Math.max(Math.sqrt(dx * dx + dy * dy + dz * dz), MIN_DISTANCE);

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

/**
 * Pulls a node towards the ellipsoid the shape of the drawing, scaled to
 * share of the way from the middle to its edges: outwards from inside it,
 * inwards from outside. Someone dead in the middle is sent out along an
 * angle their ID decides.
 */
function towardsBorder(node, cx, cy, extent, share, pull) {
  let dx = node.x - cx;
  let dy = node.y - cy;
  const dz = node.z;
  let reach = Math.hypot(dx / extent.x, dy / extent.y, dz / extent.z);
  if (reach < 1e-3) {
    const angle = ((hash(node.id) % 360) * Math.PI) / 180;
    dx = Math.cos(angle) * extent.x * 1e-3;
    dy = Math.sin(angle) * extent.y * 1e-3;
    reach = 1e-3;
  }

  const stretch = share / reach - 1;
  node.fx += dx * stretch * pull;
  node.fy += dy * stretch * pull;
  node.fz += dz * stretch * pull;
}

/**
 * Draws the map out towards the edges, in all three dimensions: the linked
 * to an ellipsoid three quarters of the way out (their springs hold their
 * groups together), the unlinked to the border itself. The one exception is
 * whoever asked for the playing song (node.centre): held in the very middle,
 * the still point the wall turns round. The song's other supporters only
 * come towards the viewer, so they are in front wherever they are.
 */
function anchor(nodes, linked, width, height, angle, place) {
  const cx = width / 2;
  const cy = height / 2;
  const extent = extentOf(width, height);
  const front = extent.z * GROUP_FRONT;
  // The camera's forward direction in the map, at this turn.
  const forwardX = -Math.sin(angle);
  const forwardZ = Math.cos(angle);

  for (const node of nodes) {
    if (place && inGroup(node)) continue;

    if (linked.has(node.id)) {
      towardsBorder(node, cx, cy, extent, BORDER_LINKED, BORDER_PULL);
    } else {
      towardsBorder(node, cx, cy, extent, RING_RADIUS, RING_PULL);
    }

    // No pull to the middle plane: held there, the map was a flat sheet,
    // and every quarter turn showed it edge on, squeezed into a narrow band
    // down the middle of the wall. As deep as it is wide, it keeps its width
    // at every angle.
    if (node.glow || node.front) {
      const near = (node.x - cx) * forwardX + node.z * forwardZ;
      const pull = (front - near) * GLOW_PULL;
      node.fx += forwardX * pull;
      node.fz += forwardZ * pull;
    }
  }
}

/** Whether a node is the playing song's requester or their group. */
function inGroup(node) {
  return !!(node.centre || node.glow || node.front);
}

/**
 * The requester's group's own physics (see ORBIT_RADIUS): whatever the rest
 * of the map did to its members is dropped, they push only each other, and
 * each is pulled to its slot on the ring round the requester. Slots go by
 * ID, so a member keeps theirs from one step to the next.
 */
function float(group, angle, width, height, scale) {
  const members = group.filter((node) => !node.centre).sort((a, b) => (a.id < b.id ? -1 : 1));
  for (const node of group) {
    node.fx = 0;
    node.fy = 0;
    node.fz = 0;
  }
  repel(members, scale);

  const extent = extentOf(width, height);
  // Behind the requester, on the camera's line of sight, so the ring is
  // drawn round them.
  const hub = cameraFront(angle, width, height, extent.z * GROUP_FRONT);
  const radiusY = extent.y * ORBIT_RADIUS;
  const radiusX = Math.min(radiusY * (width / height), extent.x * 0.8);
  // The camera's right in the map at this turn; its up is the map's y.
  const rightX = Math.cos(angle);
  const rightZ = Math.sin(angle);

  members.forEach((node, i) => {
    const slot = (2 * Math.PI * i) / members.length - angle * ORBIT_DRIFT;
    const across = Math.cos(slot) * radiusX;
    const target = {
      x: hub.x + rightX * across,
      y: hub.y + Math.sin(slot) * radiusY,
      z: hub.z + rightZ * across,
    };
    node.fx += (target.x - node.x) * ORBIT_PULL;
    node.fy += (target.y - node.y) * ORBIT_PULL;
    node.fz += (target.z - node.z) * ORBIT_PULL;
  });
}

/**
 * Keeps the requester's group still for the camera as the map turns: each
 * step, a member is turned back by exactly as much as the map turned since
 * the last, about the same axis, so where they are drawn does not move with
 * the turn. Left to forces, they trailed the requester's place round a
 * steady turn and hung off one side of them. Everyone else turns with the
 * map. node.turnedAt remembers the angle a member was last seen at.
 */
function turnWithCamera(node, angle, width) {
  if (!inGroup(node)) {
    delete node.turnedAt;
    return;
  }

  if (typeof node.turnedAt === 'number' && node.turnedAt !== angle) {
    const delta = angle - node.turnedAt;
    const cos = Math.cos(delta);
    const sin = Math.sin(delta);
    const dx = node.x - width / 2;
    const dz = node.z;
    node.x = width / 2 + dx * cos - dz * sin;
    node.z = dx * sin + dz * cos;
    const vx = node.vx;
    node.vx = vx * cos - node.vz * sin;
    node.vz = vx * sin + node.vz * cos;
  }

  node.turnedAt = angle;
}

/**
 * Advances the layout by one step, moving the nodes in place, and returns
 * how much moved in total; below SETTLED per person it can stop.
 *
 * @param {Array<{id: string, x: number, y: number, vx: number, vy: number, crew?: string, glow?: boolean}>} nodes
 * @param {Array<{a: string, b: string, weight: number}>} edges only links between the given nodes count
 * @param {number} width
 * @param {number} height
 */
export function step(nodes, edges, width, height, angle = 0) {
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
    turnWithCamera(node, angle, width);
  }

  const scale = scaleOf(width, height, nodes.length);
  repel(nodes, scale);
  springs(byId, edges, scale);
  crewPull(nodes);
  // The requester's place at this turn, if anyone holds the middle: their
  // group circles it.
  const place = nodes.some((node) => node.centre) ? requesterPlace(angle, width, height) : null;
  anchor(nodes, linked, width, height, angle, place);
  if (place) float(nodes.filter(inGroup), angle, width, height, scale);

  const depth = extentOf(width, height).z;
  let moved = 0;
  for (const node of nodes) {
    if (node.centre) {
      // Exactly at their place, where they are drawn: gliding there, they
      // trailed a fast turn and their group with them.
      const dx = place.x - node.x;
      const dy = place.y - node.y;
      const dz = place.z - node.z;
      node.x = place.x;
      node.y = place.y;
      node.z = place.z;
      node.vx = 0;
      node.vy = 0;
      node.vz = 0;
      moved += Math.hypot(dx, dy, dz);
      continue;
    }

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
  // Per person, as the screen's own loop stops: the total of a crowd never
  // falls as low as one person standing still.
  const settled = SETTLED * Math.max(1, nodes.length);

  for (let i = 0; i < maxSteps; i++) {
    if (step(nodes, edges, width, height) < settled) return i + 1;
  }

  return maxSteps;
}

/**
 * Where a crew's name goes: the middle of its members, as a large, faint
 * watermark drawn behind them (the stylesheet's .crew), so the crew reads as
 * a place with people round its name. Kept inside the drawing. Null with
 * fewer than two of them shown.
 */
export function crewLabelAt(nodes, members) {
  const ids = new Set(members);
  const shown = nodes.filter((node) => ids.has(node.id));
  if (shown.length < 2) return null;

  const middle = centroid(shown);

  return { x: middle.x, y: Math.max(middle.y, MARGIN_TOP) };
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
 * The point in the map that projected() draws in the middle of the screen,
 * `distance` towards the camera from the map's middle, at this turn: the
 * playing song's requester's place, so they are close to the camera, and so
 * big, wherever the map has turned.
 *
 * @param {number} angle
 * @param {number} width
 * @param {number} height
 * @param {number} distance px towards the camera
 */
export function cameraFront(angle, width, height, distance) {
  const tilt = TILT + TILT_SWAY * Math.sin(angle);

  return {
    x: width / 2 - distance * Math.sin(angle),
    y: height / 2 + distance * Math.tan(tilt),
    z: distance * Math.cos(angle),
  };
}

/**
 * Where the playing song's requester belongs at this turn: in the middle of
 * the screen, close to the camera. The physics glides them there, and the
 * drawing puts them there outright, so they never trail a fast turn.
 *
 * @param {number} angle
 * @param {number} width
 * @param {number} height
 */
export function requesterPlace(angle, width, height) {
  return cameraFront(angle, width, height, extentOf(width, height).z * REQUESTER_FRONT);
}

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
export function projected(node, angle, width, height, zoom = 1, reach = extentOf(width, height).z) {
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

/** How many links each person may have in the drawn backbone. */
export const BACKBONE_PER_PERSON = 2;

/**
 * The links worth drawing: a backbone that keeps the graph readable however
 * big the party gets. Every song links all its supporters, so twenty fans of
 * one song make 190 links, and the strong ones drown.
 *
 * First every link `keep` asks for, whatever the budget. Then, while both
 * ends have fewer than perPerson links, the strongest links that join what
 * is not yet joined (a maximum spanning forest, so the few lines there are
 * hold groups together rather than close loops), then the strongest of the
 * rest. Nobody goes over the budget for the forest: with four each, someone
 * everyone was tied to drew a fan of lines, and the wall was a hairball. A
 * person whose every link leads to someone already full shows none. Ties go by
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

  const room = (edge) => (degree.get(edge.a) ?? 0) < perPerson && (degree.get(edge.b) ?? 0) < perPerson;
  const join = (edge) => parent.set(find(edge.a), find(edge.b));

  for (const edge of sorted) {
    if (!keep(edge)) continue;
    take(edge);
    join(edge);
  }

  for (const edge of sorted) {
    if (kept.has(edge) || !room(edge) || find(edge.a) === find(edge.b)) continue;
    join(edge);
    take(edge);
  }

  for (const edge of sorted) {
    if (!kept.has(edge) && room(edge)) take(edge);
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
