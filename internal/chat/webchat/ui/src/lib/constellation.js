// The taste constellation's physics: a small force layout, kept free of
// Svelte and the DOM so it can be tested and reasoned about on its own.
//
// People are nodes. Everyone has at most one link, their dance partner (a
// spring), and nobody stands still: every couple, and everyone without a
// partner, roams the whole wall on its own path (roam, roamTarget), partners
// circling each other, while the push between everyone keeps them apart.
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
 * Pull towards the camera for the playing song's supporters (node.glow), in
 * the camera's own frame, so they stay in front as the map turns; and how
 * close, as a share of the map's depth.
 */
const GLOW_PULL = 0.03;
const GROUP_FRONT = 0.7;
/**
 * Partners (two people whose one link is to each other) circle each other
 * round the point between them, in the wall's own plane, so the turning is
 * seen (about the vertical, it only read as sliding to and fro): this hard,
 * px per step² at the reference size, either way round by their IDs.
 */
const PAIR_SWIRL = 0.35;
/**
 * And they change direction now and then: a couple's turn follows a slow
 * wave of its own, between SPIN_MIN_MS and twice that long, flattened so it
 * turns at full speed most of the time and slows, stops and reverses in
 * between.
 */
const SPIN_MIN_MS = 12_000;
const SPIN_FLAT = 1.8;
/**
 * How hard dance pairs (and anyone without a partner) push each other apart,
 * whatever the distance: falling off with the distance, not its square, so
 * the pairs spread over the whole wall instead of standing in clumps, which
 * the short-range push left them in. Both partners get the same push, so a
 * pair moves as one.
 */
const PAIR_SPREAD = 8;
/**
 * The dancers roam the whole wall, each couple (or single dancer) on its own:
 * it follows a point that wanders its own way through the room, in all three
 * dimensions, made of slow waves with frequencies and phases of its own, so
 * no two couples move alike and nobody circles the middle. ROAM_REACH is how
 * far out that point goes (a share of the way to the edges), ROAM_SPEED its
 * pace (radians per second, varied per couple), ROAM_PULL how closely the
 * couple follows it.
 */
const ROAM_REACH = 1;
const ROAM_SPEED = 0.16;
const ROAM_PULL = 0.006;
/**
 * How hard the playing song's requester (node.centre), with their partner, is
 * pulled to the middle of the wall instead of roaming: the others roam round
 * them.
 */
const CENTRE_PULL = 0.03;
/**
 * How far back and how far forward (shares of the map's depth) the wandering
 * goes: deep enough that a crowd has a back row, and far enough forward that
 * everyone comes up to the front now and then, big enough to read.
 */
const ROAM_BACK = -0.75;
const ROAM_FRONT = 0.75;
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

/** How light (HSL percent) the cover's accent is drawn: bright, for the playing song's links and glow. */
const ACCENT_LIGHTNESS = 62;

/**
 * The cover's accent, as [r, g, b]: its most colourful colour, made as
 * saturated as the crews and a little brighter, for what the wall draws for
 * the playing song (its supporters' links and glow, a new link's flash), so
 * those match the cover instead of the app's own green. A grey cover gives
 * the first fixed crew hue.
 *
 * @param {number[][]} palette [[r, g, b], ...]
 * @returns {number[]}
 */
export function accentOf(palette) {
  let best = null;
  let most = -1;
  for (const [r, g, b] of palette) {
    const chroma = Math.max(r, g, b) - Math.min(r, g, b);
    if (hueOf([r, g, b]) !== null && chroma > most) {
      most = chroma;
      best = [r, g, b];
    }
  }

  return hslToRgb(best ? hueOf(best) : CREW_HUES[0], CREW_SATURATION / 100, ACCENT_LIGHTNESS / 100);
}

/** HSL (hue in degrees, the rest 0–1) to [r, g, b]. */
function hslToRgb(hue, saturation, lightness) {
  const chroma = (1 - Math.abs(2 * lightness - 1)) * saturation;
  const x = chroma * (1 - Math.abs(((hue / 60) % 2) - 1));
  const m = lightness - chroma / 2;
  const [r, g, b] =
    hue < 60 ? [chroma, x, 0] : hue < 120 ? [x, chroma, 0] : hue < 180 ? [0, chroma, x] : hue < 240 ? [0, x, chroma] : hue < 300 ? [x, 0, chroma] : [chroma, 0, x];

  return [r, g, b].map((value) => Math.round((value + m) * 255));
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
  const lift = (((scramble(hash(`${id}/z`)) % 180) - 90) * Math.PI) / 180;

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

/**
 * Pushes the dance pairs apart, each pair (or single person) as one: see
 * PAIR_SPREAD.
 */
function spreadPairs(nodes, byId, edges, scale) {
  const unitOf = new Map();
  for (const edge of edges) {
    if (byId.has(edge.a) && byId.has(edge.b) && !unitOf.has(edge.a) && !unitOf.has(edge.b)) {
      const unit = [byId.get(edge.a), byId.get(edge.b)];
      unitOf.set(edge.a, unit);
      unitOf.set(edge.b, unit);
    }
  }

  const units = [];
  for (const node of nodes) {
    if (!unitOf.has(node.id)) {
      units.push([node]);
    } else if (unitOf.get(node.id)[0] === node) {
      units.push(unitOf.get(node.id));
    }
  }

  const centres = units.map((members) => centroid(members));
  const strength = PAIR_SPREAD * scale * scale;
  for (let i = 0; i < units.length; i++) {
    const a = centres[i];
    for (let j = i + 1; j < units.length; j++) {
      const b = centres[j];
      let dx = b.x - a.x;
      let dy = b.y - a.y;
      let dz = b.z - a.z;
      const distance = Math.max(Math.sqrt(dx * dx + dy * dy + dz * dz), MIN_DISTANCE);
      // Falls off with the distance, and normalised: per unit of direction.
      const force = strength / (distance * distance);
      dx *= force;
      dy *= force;
      dz *= force;
      for (const node of units[i]) {
        node.fx -= dx;
        node.fy -= dy;
        node.fz -= dz;
      }
      for (const node of units[j]) {
        node.fx += dx;
        node.fy += dy;
        node.fz += dz;
      }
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
    // Never shorter than the room the pair needs for its song's cover (pairRoom).
    const rest = Math.max((REST_LENGTH * scale) / (1 + REST_SHRINK * (weight - 1)), edge.minLength ?? 0);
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

/**
 * Brings the playing song's supporters (node.glow) towards the viewer, in
 * the camera's own frame, so they are in front wherever they roam.
 */
function anchor(nodes, linked, width, height, angle) {
  const cx = width / 2;
  const front = extentOf(width, height).z * GROUP_FRONT;
  // The camera's forward direction in the map, at this turn.
  const forwardX = -Math.sin(angle);
  const forwardZ = Math.cos(angle);

  for (const node of nodes) {
    if (!node.glow) continue;
    const near = (node.x - cx) * forwardX + node.z * forwardZ;
    const pull = (front - near) * GLOW_PULL;
    node.fx += forwardX * pull;
    node.fz += forwardZ * pull;
  }
}

/** A hash with its bits mixed (murmur3's finalizer), so close inputs give unrelated outputs. */
export function scramble(value) {
  let h = value >>> 0;
  h = Math.imul(h ^ (h >>> 16), 0x85ebca6b);
  h = Math.imul(h ^ (h >>> 13), 0xc2b2ae35);
  return (h ^ (h >>> 16)) >>> 0;
}

/**
 * Where a couple's wandering point is at a moment: see ROAM_REACH. In depth
 * it stays behind where the playing song's supporters come to (GROUP_FRONT),
 * so they are in front however the others roam.
 */
export function roamTarget(key, now, width, height) {
  const extent = extentOf(width, height);
  const h = hash(key);
  const wave = (salt) => {
    // Scrambled: hash() of two keys that differ in their last characters
    // differs by a few tens, which gave x and y the same frequency and phase
    // and sent every couple along one diagonal.
    const k = scramble(hash(`${key}/${salt}`));
    const fast = ROAM_SPEED * (0.55 + (k % 1000) / 1000);
    const slow = ROAM_SPEED * (0.25 + ((k >> 10) % 1000) / 2000);
    const t = now / 1000;
    return 0.6 * Math.sin(t * fast + (k % 628) / 100) + 0.4 * Math.sin(t * slow + ((k >> 3) % 628) / 100);
  };
  return {
    x: width / 2 + extent.x * ROAM_REACH * wave(`x${h % 7}`),
    y: height / 2 + extent.y * ROAM_REACH * wave(`y${h % 5}`),
    z: extent.z * (ROAM_BACK + ((ROAM_FRONT - ROAM_BACK) * (1 + wave(`z${h % 3}`))) / 2),
  };
}

/**
 * Lets every couple (or single dancer) roam the wall on its own: both
 * partners follow the couple's wandering point (roamTarget), so the couple
 * travels together while partners still circle each other (partners). The
 * playing song's requester and their partner hold the middle instead.
 */
function roam(nodes, byId, edges, now, width, height) {
  const coupleOf = new Map();
  for (const edge of edges) {
    if (byId.has(edge.a) && byId.has(edge.b) && !coupleOf.has(edge.a) && !coupleOf.has(edge.b)) {
      const couple = { key: edgeKey(edge.a, edge.b), members: [byId.get(edge.a), byId.get(edge.b)] };
      coupleOf.set(edge.a, couple);
      coupleOf.set(edge.b, couple);
    }
  }

  const done = new Set();
  for (const node of nodes) {
    const couple = coupleOf.get(node.id) ?? { key: node.id, members: [node] };
    if (done.has(couple.key)) continue;
    done.add(couple.key);
    const centre = centroid(couple.members);
    // The requester's couple holds the middle of the wall; everyone else roams.
    if (couple.members.some((member) => member.centre)) {
      for (const member of couple.members) {
        member.fx += (width / 2 - centre.x) * CENTRE_PULL;
        member.fy += (height / 2 - centre.y) * CENTRE_PULL;
      }
      continue;
    }
    const target = roamTarget(couple.key, now, width, height);
    // The playing song's supporters roam across the wall only: their depth
    // is the pull to the front's.
    const glowing = couple.members.some((member) => member.glow);
    for (const member of couple.members) {
      member.fx += (target.x - centre.x) * ROAM_PULL;
      member.fy += (target.y - centre.y) * ROAM_PULL;
      if (!glowing) member.fz += (target.z - centre.z) * ROAM_PULL;
    }
  }
}

/** Which way, and how hard (-1 to 1), a couple turns at a moment: see SPIN_MIN_MS. */
export function spinOf(key, now) {
  const k = hash(`${key}/spin`);
  const period = SPIN_MIN_MS * (1 + (k % 1000) / 1000);
  const phase = ((k >> 10) % 628) / 100;
  return Math.max(-1, Math.min(1, SPIN_FLAT * Math.sin((now / period) * 2 * Math.PI + phase)));
}

/** How hard partners closer than their room are pushed apart, per step. */
const PAIR_ROOM_PUSH = 0.25;
/** How hard partners are pulled to the same depth, so neither hides the other. */
const PAIR_LEVEL = 0.05;

/**
 * Keeps dance partners far enough apart in the wall's plane for their song's
 * cover to fit between them (edge.minLength, from pairRoomNeeded), and level
 * in depth, so their gap on screen is their gap in the plane.
 */
function pairRoom(byId, edges) {
  for (const edge of edges) {
    const room = edge.minLength ?? 0;
    const a = byId.get(edge.a);
    const b = byId.get(edge.b);
    if (!a || !b || !(room > 0)) continue;

    const dz = (b.z ?? 0) - (a.z ?? 0);
    a.fz += dz * PAIR_LEVEL;
    b.fz -= dz * PAIR_LEVEL;

    let dx = b.x - a.x;
    let dy = b.y - a.y;
    let distance = Math.hypot(dx, dy);
    if (distance >= room) continue;
    if (distance < 1) {
      // On top of each other: apart along a direction of their own.
      const turn = (hash(edgeKey(edge.a, edge.b)) % 628) / 100;
      dx = Math.cos(turn);
      dy = Math.sin(turn);
      distance = 1;
    }

    const push = (room - distance) * PAIR_ROOM_PUSH;
    a.fx -= (dx / distance) * push;
    a.fy -= (dy / distance) * push;
    b.fx += (dx / distance) * push;
    b.fy += (dy / distance) * push;
  }
}

/**
 * How far apart in the layout two partners have to be for their song's cover
 * to fit between them on screen: both dots' drawn radii plus the cover's side
 * with its margin (cardBetween), turned into layout units by how far apart
 * they are drawn for how far apart they are laid out. 0 when that cannot be
 * told (the two on top of each other).
 *
 * @param {{x: number, y: number}} screenA a as drawn
 * @param {{x: number, y: number}} screenB b as drawn
 * @param {{x: number, y: number}} layoutA a in the layout
 * @param {{x: number, y: number}} layoutB b in the layout
 * @param {number} radiusA a's dot as drawn
 * @param {number} radiusB b's dot as drawn
 * @param {number} card the cover's side as drawn
 */
export function pairRoomNeeded(screenA, screenB, layoutA, layoutB, radiusA, radiusB, card) {
  const onScreen = Math.hypot(screenB.x - screenA.x, screenB.y - screenA.y);
  const inLayout = Math.hypot(layoutB.x - layoutA.x, layoutB.y - layoutA.y);
  if (!(onScreen > 1) || !(inLayout > 1)) return 0;

  const needed = radiusA + radiusB + card / CARD_FILL;
  return needed / (onScreen / inLayout);
}

/**
 * Partners dance round each other (see PAIR_SWIRL): each is pushed round
 * their shared middle in the wall's plane.
 */
function partners(byId, edges, scale, now) {
  for (const edge of edges) {
    const a = byId.get(edge.a);
    const b = byId.get(edge.b);
    if (!a || !b) continue;
    const dx = b.x - a.x;
    const dy = b.y - a.y;
    const distance = Math.hypot(dx, dy);
    if (distance < 1) continue;
    const way = spinOf(edgeKey(edge.a, edge.b), now);
    // A quarter turn of a→b in the wall's plane.
    const fx = (-dy / distance) * PAIR_SWIRL * scale * way;
    const fy = (dx / distance) * PAIR_SWIRL * scale * way;
    a.fx -= fx;
    a.fy -= fy;
    b.fx += fx;
    b.fy += fy;
  }
}

/**
 * Advances the layout by one step, moving the nodes in place, and returns
 * how much moved in total; below SETTLED per person it can stop.
 *
 * @param {Array<{id: string, x: number, y: number, vx: number, vy: number, crew?: string, glow?: boolean}>} nodes
 * @param {Array<{a: string, b: string, weight: number}>} edges only links between the given nodes count
 * @param {number} width
 * @param {number} height
 * @param {number} [angle] the map's turn, radians
 * @param {number} [now] ms, for the drift while a requester's crew has the wall
 */
export function step(nodes, edges, width, height, angle = 0, now = 0) {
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

  const scale = scaleOf(width, height, nodes.length);
  repel(nodes, scale);
  spreadPairs(nodes, byId, edges, scale);
  springs(byId, edges, scale);
  pairRoom(byId, edges);
  // Everyone roams on their own; the playing song's supporters still come
  // to the front. No crew huddles and no shell: they made one clump, and
  // the old swirl made everyone circle the middle together.
  roam(nodes, byId, edges, now, width, height);
  // Circling needs time to pass: settle() (reduced motion) comes to rest.
  if (now) partners(byId, edges, scale, now);
  anchor(nodes, linked, width, height, angle);

  const depth = extentOf(width, height).z;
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

    // The edges of the drawing are walls: whoever reaches one stops going
    // that way, rather than pushing against it for ever.
    const x = Math.min(Math.max(node.x + node.vx, MARGIN_X), Math.max(width - MARGIN_X, MARGIN_X));
    const y = Math.min(Math.max(node.y + node.vy, MARGIN_TOP), Math.max(height - MARGIN_BOTTOM, MARGIN_TOP));
    const z = Math.min(Math.max(node.z + node.vz, -depth), depth);
    if (x !== node.x + node.vx) node.vx = 0;
    if (y !== node.y + node.vy) node.vy = 0;
    if (z !== node.z + node.vz) node.vz = 0;
    node.x = x;
    node.y = y;
    node.z = z;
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

/**
 * How far the camera is from the middle, in reaches of the map: nearer
 * exaggerates the depth. cameraFor() moves it between CAMERA_NEAR and
 * CAMERA_FAR so the person in front is big enough to read; CAMERA is where it
 * stands without being told.
 */
const CAMERA = 1.7;
const CAMERA_NEAR = 0.9;
const CAMERA_FAR = 2.8;
/**
 * How much of the perspective goes into where someone is drawn, as a power of
 * their depth (1 a true camera, 0 none). Size and dimming take all of it; the
 * position little, so the back of the room does not shrink into the middle
 * and the crowd spreads over the whole wall.
 */
const POSITION_PERSPECTIVE = 0.3;
/** The nearest the camera may get to anything, in reaches, so nothing flies past it. */
const NEAREST = 0.35;
/** How far, in radians, the map leans towards the viewer, so its depth reads as depth. */
const TILT = 0.2;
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

/** A node turned by angle about the map's vertical axis and leant towards the viewer: x, y and depth (towards the camera) from the middle. */
function inCameraFrame(node, angle, width, height) {
  const dx = node.x - width / 2;
  const dy = node.y - height / 2;
  const dz = node.z ?? 0;

  // The turn, about the vertical axis.
  const cos = Math.cos(angle);
  const sin = Math.sin(angle);
  const x1 = dx * cos + dz * sin;
  const z1 = dz * cos - dx * sin;

  // The lean, swaying with the turn (a function of the angle, so it never jumps).
  const tilt = TILT + TILT_SWAY * Math.sin(angle);
  return {
    x: x1,
    y: dy * Math.cos(tilt) - z1 * Math.sin(tilt),
    z: dy * Math.sin(tilt) + z1 * Math.cos(tilt),
  };
}

/**
 * Where to put the camera (in reaches, for projected) so that whoever is
 * nearest it is drawn at perspective scale `want`: a crowd, drawn small,
 * needs a deep room for the one in front to be big enough to read, and a
 * few people need hardly any. Between CAMERA_NEAR and CAMERA_FAR, and never
 * closer to anyone than NEAREST.
 *
 * @param {Array<{x: number, y: number, z?: number}>} nodes
 * @param {number} angle
 * @param {number} width
 * @param {number} height
 * @param {number} reach from reachOf
 * @param {number} want the perspective scale wanted for the nearest
 */
export function cameraFor(nodes, angle, width, height, reach, want) {
  let front = -Infinity;
  for (const node of nodes) front = Math.max(front, inCameraFrame(node, angle, width, height).z / reach);
  if (!Number.isFinite(front) || !(want > 1) || front <= 0) return want > 1 ? CAMERA_NEAR : CAMERA_FAR;

  // depth = camera / (camera - front), solved for the camera.
  const camera = (front * want) / (want - 1);
  return Math.min(CAMERA_FAR, Math.max(CAMERA_NEAR, front + NEAREST, camera));
}

/**
 * Where a node is drawn when the map is turned by angle (radians) about its
 * vertical axis, leaning towards the viewer and seen in perspective from a
 * camera CAMERA reaches away. Distances keep their true proportions in all
 * three dimensions; whoever would still leave the drawing is held at its
 * edge. `depth` is the perspective scale (about 0.6 at the back of the map to
 * 2.4 at its front, from CAMERA; cameraFor picks one per room) to size and
 * dim the node by; `zoom` brings the camera closer, for the kick.
 *
 * @param {{x: number, y: number, z?: number}} node
 * @param {number} angle
 * @param {number} width
 * @param {number} height
 * @param {number} [zoom]
 * @param {number} [reach] from reachOf; defaults to the deepest the map may get
 * @param {number} [distance] the camera's distance in reaches, from cameraFor
 */
export function projected(node, angle, width, height, zoom = 1, reach = extentOf(width, height).z, distance = CAMERA) {
  const { x: x1, y: y2, z: z2 } = inCameraFrame(node, angle, width, height);
  const camera = distance * reach;
  const depth = (zoom * camera) / Math.max(camera - z2, NEAREST * reach);
  const spread = depth ** POSITION_PERSPECTIVE;
  const x = width / 2 + x1 * spread;
  const y = height / 2 + y2 * spread;

  return {
    ...node,
    x: Math.min(Math.max(x, MARGIN_X), Math.max(width - MARGIN_X, MARGIN_X)),
    y: Math.min(Math.max(y, MARGIN_TOP), Math.max(height - MARGIN_BOTTOM, MARGIN_TOP)),
    depth,
  };
}

/**
 * How many links each person may have in the drawn backbone: one, their dance
 * partner. With three each, a full room without a crew in the middle drew a
 * tangle of lines from every dot.
 */
export const BACKBONE_PER_PERSON = 1;

/**
 * The links worth drawing: a backbone that keeps the graph readable however
 * big the party gets. Every song links all its supporters, so twenty fans of
 * one song make 190 links, and the strong ones drown.
 *
 * First the links `keep` asks for, while both ends have room. Then, while both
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
 * @param {number | ((id: string) => number)} perPerson the same budget for all, or each person's
 * @param {(edge: E) => boolean} [keep]
 * @returns {E[]}
 */
export function backbone(edges, perPerson, keep = () => false) {
  const budget = typeof perPerson === 'function' ? perPerson : () => perPerson;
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

  const room = (edge) => (degree.get(edge.a) ?? 0) < budget(edge.a) && (degree.get(edge.b) ?? 0) < budget(edge.b);
  const join = (edge) => parent.set(find(edge.a), find(edge.b));

  for (const edge of sorted) {
    if (!keep(edge) || !room(edge)) continue;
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
export const FIT_MAX = 2;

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

/**
 * The side a song's card would like between two dancers: never bigger than
 * the smaller of the two dots, so the cover never outweighs either person.
 *
 * @param {number} radiusA a's dot as drawn
 * @param {number} radiusB b's dot as drawn
 */
export function cardSide(radiusA, radiusB) {
  return 2 * Math.min(radiusA, radiusB);
}

/** How much of the free gap between two dancers a song's card may fill. */
export const CARD_FILL = 0.9;

/**
 * Where a song's card goes on the line between two dancers, and how big it
 * is: `preferred` across, but never more than fits between the two dots (the
 * distance between their centres less both radii), and centred in that gap,
 * so a big dot and a small one do not push it onto either. The card is a
 * square turned along the line, so its side is all it takes up along it.
 * Size 0 when the dots touch or overlap: no room for a card.
 *
 * @param {{x: number, y: number}} a
 * @param {{x: number, y: number}} b
 * @param {number} radiusA a's dot as drawn
 * @param {number} radiusB b's dot as drawn
 * @param {number} preferred the side the card would like
 */
export function cardBetween(a, b, radiusA, radiusB, preferred) {
  const dx = b.x - a.x;
  const dy = b.y - a.y;
  const distance = Math.hypot(dx, dy);
  const gap = distance - radiusA - radiusB;
  if (!(gap > 0)) return { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2, size: 0 };

  const along = (radiusA + gap / 2) / distance;
  return { x: a.x + dx * along, y: a.y + dy * along, size: Math.min(preferred, gap * CARD_FILL) };
}
