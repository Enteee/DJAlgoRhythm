import assert from 'node:assert/strict';
import test from 'node:test';

import { backbone, BACKBONE_PER_PERSON, dislikes, fitScale, FIT_MAX, FIT_MIN, crewColor, crewColors, crewHues, hueOf, crewLabelAt, edgeKey, projected, step, turned, MARGIN_X, newEdges, seedPosition, settle } from './constellation.js';

const WIDTH = 400;
const HEIGHT = 300;

/** Nodes at their seed positions, at rest. */
function nodes(...ids) {
  return ids.map((id) => ({ id, ...seedPosition(id, WIDTH, HEIGHT), vx: 0, vy: 0 }));
}

function distance(a, b) {
  // In all three dimensions: the map has depth, and a pair can stand apart along it.
  return Math.hypot(a.x - b.x, a.y - b.y, (a.z ?? 0) - (b.z ?? 0));
}

function byId(list) {
  return Object.fromEntries(list.map((node) => [node.id, node]));
}

test('a link has one key whichever way round it is named', () => {
  assert.equal(edgeKey('ana', 'ben'), edgeKey('ben', 'ana'));
  assert.notEqual(edgeKey('ana', 'ben'), edgeKey('ana', 'cleo'));
});

test('only links that were not there before are new', () => {
  const before = [{ a: 'ana', b: 'ben' }];
  const after = [{ a: 'ben', b: 'ana' }, { a: 'ana', b: 'cleo' }];

  assert.deepEqual(newEdges(before, after), [{ a: 'ana', b: 'cleo' }]);
});

test('people appear where they appeared before', () => {
  assert.deepEqual(seedPosition('ana', WIDTH, HEIGHT), seedPosition('ana', WIDTH, HEIGHT));
});

test('linked people end up closer than people with nothing in common', () => {
  const layout = nodes('ana', 'ben', 'cleo', 'dan');
  const edges = [{ a: 'ana', b: 'ben', weight: 2 }];

  settle(layout, edges, WIDTH, HEIGHT);

  const at = byId(layout);
  assert.ok(distance(at.ana, at.ben) < distance(at.ana, at.cleo), 'ana should sit nearer ben than cleo');
  assert.ok(distance(at.ana, at.ben) < distance(at.cleo, at.dan), 'the linked pair should be the closest');
});

/** How far out a node sits, in the map's three dimensions: 0 in the middle, about 1 at its edges. */
function outwards(node, width, height) {
  const ex = width / 2 - MARGIN_X;
  return Math.hypot((node.x - width / 2) / ex, (node.y - height / 2) / (height / 2), (node.z ?? 0) / ex);
}

test('the map is drawn out towards its edges, not into a knot in its middle', () => {
  const wide = { width: 1600, height: 900 };
  const ids = ['ana', 'ben', 'cleo', 'dan', 'eva', 'finn', 'gus', 'hal'];
  const layout = ids.map((id) => ({ id, ...seedPosition(id, wide.width, wide.height), vx: 0, vy: 0 }));
  const edges = [
    { a: 'ana', b: 'ben', weight: 2 },
    { a: 'ben', b: 'cleo', weight: 1 },
    { a: 'dan', b: 'eva', weight: 2 },
    { a: 'eva', b: 'finn', weight: 1 },
  ];

  settle(layout, edges, wide.width, wide.height, 3000);

  for (const node of layout) {
    const out = outwards(node, wide.width, wide.height);
    assert.ok(out > 0.5, `${node.id} sits only ${out.toFixed(2)} of the way out`);
  }
});

test('people without a link float out along the border', () => {
  const wide = { width: 1600, height: 900 };
  const layout = ['gus', 'hal', 'ivy'].map((id) => ({ id, ...seedPosition(id, wide.width, wide.height), vx: 0, vy: 0 }));

  settle(layout, [], wide.width, wide.height, 3000);

  for (const node of layout) {
    const out = outwards(node, wide.width, wide.height);
    assert.ok(out > 0.8, `${node.id} sits only ${out.toFixed(2)} of the way out`);
  }
});

test('whoever asked for the playing song holds the middle while the rest spread round them', () => {
  const wide = { width: 1600, height: 900 };
  const ids = ['ana', 'ben', 'cleo', 'dan', 'eva'];
  const layout = ids.map((id) => ({ id, ...seedPosition(id, wide.width, wide.height), vx: 0, vy: 0 }));
  const centre = layout.find((node) => node.id === 'ana');
  centre.centre = true;
  centre.glow = true;
  const edges = [
    { a: 'ana', b: 'ben', weight: 2 },
    { a: 'ana', b: 'cleo', weight: 1 },
    { a: 'dan', b: 'eva', weight: 1 },
  ];

  settle(layout, edges, wide.width, wide.height, 3000);

  for (const node of layout) {
    if (node !== centre) assert.ok(outwards(node, wide.width, wide.height) > 0.3, `${node.id} crowds the middle`);
  }

  // Drawn in the middle of the screen, and nearer the camera than anyone.
  const shownCentre = projected(centre, 0, wide.width, wide.height);
  assert.ok(Math.hypot(shownCentre.x - wide.width / 2, shownCentre.y - wide.height / 2) < 30, 'ana is drawn off the middle');
  for (const node of layout) {
    if (node !== centre) assert.ok(projected(node, 0, wide.width, wide.height).depth < shownCentre.depth, `${node.id} is nearer than ana`);
  }

  // Turned, the map keeps them there: their place follows the camera.
  for (let i = 0; i < 400; i++) step(layout, edges, wide.width, wide.height, 2);
  const turned = projected(centre, 2, wide.width, wide.height);
  assert.ok(Math.hypot(turned.x - wide.width / 2, turned.y - wide.height / 2) < 30, 'after a turn ana is drawn off the middle');
});

test('nobody leaves the drawing, name and all', () => {
  const layout = nodes('ana', 'ben', 'cleo', 'dan', 'eva', 'finn', 'gus', 'hal');

  settle(layout, [], WIDTH, HEIGHT);

  for (const node of layout) {
    assert.ok(node.x >= MARGIN_X && node.x <= WIDTH - MARGIN_X, `${node.id} at x=${node.x}`);
    assert.ok(node.y >= 0 && node.y <= HEIGHT, `${node.id} at y=${node.y}`);
  }
});

test('the layout settles', () => {
  const layout = nodes('ana', 'ben', 'cleo');
  const steps = settle(layout, [{ a: 'ana', b: 'ben', weight: 1 }], WIDTH, HEIGHT, 2000);

  assert.ok(steps < 2000, 'it should come to rest');
});

test('a crew name needs two of its members on screen and sits in their middle', () => {
  const layout = [
    { id: 'ana', x: 100, y: 100 },
    { id: 'ben', x: 200, y: 140 },
    { id: 'cleo', x: 150, y: 180 },
  ];

  assert.equal(crewLabelAt(layout, ['ana', 'zoe']), null);
  assert.deepEqual(crewLabelAt(layout, ['ana', 'ben', 'cleo']), { x: 150, y: 140 });
});

test('a crew keeps its color, and nobody without a crew gets one', () => {
  assert.equal(crewColor('c1'), crewColor('c1'));
  assert.equal(crewColor(undefined), 'var(--dim)');
});

test('a whole column settles too, and spreads people further apart', () => {
  const small = nodes('ana', 'ben', 'cleo');
  const big = ['ana', 'ben', 'cleo'].map((id) => ({ id, ...seedPosition(id, 900, 800), vx: 0, vy: 0 }));
  const edges = [{ a: 'ana', b: 'ben', weight: 1 }];

  settle(small, edges, WIDTH, HEIGHT, 2000);
  const steps = settle(big, edges, 900, 800, 2000);

  assert.ok(steps < 2000, 'it should come to rest');
  assert.ok(distance(big[0], big[1]) > distance(small[0], small[1]), 'a bigger drawing should use its room');
});

test('turning the map moves people round the middle and keeps them on screen', () => {
  const middle = { id: 'mid', x: WIDTH / 2, y: HEIGHT / 2 };
  const right = { id: 'right', x: WIDTH - 80, y: HEIGHT / 2 };

  assert.deepEqual(turned(middle, 1, WIDTH, HEIGHT), middle);
  assert.deepEqual(turned(right, 0, WIDTH, HEIGHT), right);

  const quarter = turned(right, Math.PI / 2, WIDTH, HEIGHT);
  assert.ok(Math.abs(quarter.x - WIDTH / 2) < 1e-9, 'a quarter turn takes the right-hand side to the middle');
  assert.ok(quarter.y > HEIGHT / 2, 'and down, clockwise on screen');

  const corner = turned({ id: 'corner', x: WIDTH - MARGIN_X, y: 10 }, Math.PI / 4, WIDTH, HEIGHT);
  assert.ok(corner.x <= WIDTH - MARGIN_X && corner.y >= 0, 'a corner is held at the edge');
});

/** The hue of an hsl() colour string. */
function hueIn(color) {
  return Number(/hsl\((\d+)/.exec(color)[1]);
}

function apart(a, b) {
  const d = Math.abs(a - b) % 360;
  return Math.min(d, 360 - d);
}

test('the crews take their hues from the cover', () => {
  // A red and a blue cover: the first two crews wear red and blue.
  const hues = crewHues([[200, 30, 30], [30, 60, 200]], 2);
  assert.ok(apart(hues[0], hueOf([200, 30, 30])) < 1, `first hue ${hues[0]} is not the cover's red`);
  assert.ok(apart(hues[1], hueOf([30, 60, 200])) < 1, `second hue ${hues[1]} is not the cover's blue`);
});

test('no two crews look alike, even when the cover has fewer colours than there are crews', () => {
  const colors = crewColors(['c1', 'c2', 'c3', 'c4', 'c5'], [[200, 30, 30], [190, 40, 35]]);
  const hues = [...colors.values()].map(hueIn);
  assert.equal(new Set(hues).size, 5);
  for (let i = 0; i < hues.length; i++) {
    for (let j = i + 1; j < hues.length; j++) {
      assert.ok(apart(hues[i], hues[j]) >= 30, `crews ${i} and ${j} are only ${apart(hues[i], hues[j])} degrees apart`);
    }
  }
});

test('a grey cover still gives the crews colours', () => {
  const colors = crewColors(['c1', 'c2'], [[40, 40, 40], [200, 200, 200]]);
  assert.equal(colors.size, 2);
  assert.notEqual(hueIn(colors.get('c1')), hueIn(colors.get('c2')));
});

test('the graph and the people list get the same colours whatever order they list the crews in', () => {
  const palette = [[200, 30, 30], [30, 60, 200], [30, 180, 60]];
  const one = crewColors(['a', 'b', 'c'], palette);
  const other = crewColors(['c', 'a', 'b'], palette);
  for (const id of ['a', 'b', 'c']) assert.equal(one.get(id), other.get(id));
});

test('whoever is behind the playing song comes to the front', () => {
  const layout = nodes('ana', 'ben', 'cleo');
  layout[0].glow = true;
  settle(layout, [{ a: 'ana', b: 'ben', weight: 1 }, { a: 'ben', b: 'cleo', weight: 1 }], WIDTH, HEIGHT, 2000);
  // Nearer the camera (at turn 0, the camera looks along z) than the people it is linked to.
  assert.ok(layout[0].z > layout[1].z && layout[0].z > layout[2].z, `the glowing one is at z ${layout[0].z}, not in front`);
});

test('nodes from before the map had depth simply start on its middle plane', () => {
  const flat = [
    { id: 'ana', x: 150, y: 150, vx: 0, vy: 0 },
    { id: 'ben', x: 250, y: 150, vx: 0, vy: 0 },
  ];
  step(flat, [], WIDTH, HEIGHT);
  for (const node of flat) assert.ok(Number.isFinite(node.z), `${node.id} has no usable z`);
});

test('the projection keeps the middle in the middle and draws the near side bigger', () => {
  const middle = projected({ id: 'm', x: WIDTH / 2, y: HEIGHT / 2, z: 0 }, 1.2, WIDTH, HEIGHT);
  assert.ok(Math.abs(middle.x - WIDTH / 2) < 1e-9 && Math.abs(middle.y - HEIGHT / 2) < 1e-9);

  const near = projected({ id: 'n', x: WIDTH / 2, y: HEIGHT / 2, z: 60 }, 0, WIDTH, HEIGHT);
  const far = projected({ id: 'f', x: WIDTH / 2, y: HEIGHT / 2, z: -60 }, 0, WIDTH, HEIGHT);
  assert.ok(near.depth > 1 && far.depth < 1, `near ${near.depth}, far ${far.depth}`);

  // Half a turn brings the back to the front.
  const turnedRound = projected({ id: 'f', x: WIDTH / 2, y: HEIGHT / 2, z: -60 }, Math.PI, WIDTH, HEIGHT);
  assert.ok(turnedRound.depth > 1, `after half a turn the far one is still at depth ${turnedRound.depth}`);
});

test('the projection keeps everyone on screen and the kick brings the camera closer', () => {
  for (let angle = 0; angle < 2 * Math.PI; angle += 0.3) {
    const corner = projected({ id: 'c', x: WIDTH - 1, y: 1, z: 80 }, angle, WIDTH, HEIGHT);
    assert.ok(corner.x >= MARGIN_X && corner.x <= WIDTH - MARGIN_X, `off screen at angle ${angle}`);
  }
  const still = projected({ id: 'a', x: 100, y: 100, z: 0 }, 0.5, WIDTH, HEIGHT);
  const kicked = projected({ id: 'a', x: 100, y: 100, z: 0 }, 0.5, WIDTH, HEIGHT, 1.05);
  assert.ok(kicked.depth > still.depth);
});

/** The connected groups of a set of links, as sorted ID lists, sorted. */
function components(edges) {
  const next = new Map();
  for (const { a, b } of edges) {
    if (!next.has(a)) next.set(a, new Set());
    if (!next.has(b)) next.set(b, new Set());
    next.get(a).add(b);
    next.get(b).add(a);
  }
  const seen = new Set();
  const groups = [];
  for (const start of next.keys()) {
    if (seen.has(start)) continue;
    const group = [];
    const todo = [start];
    seen.add(start);
    while (todo.length) {
      const id = todo.pop();
      group.push(id);
      for (const other of next.get(id)) {
        if (!seen.has(other)) {
          seen.add(other);
          todo.push(other);
        }
      }
    }
    groups.push(group.sort().join(','));
  }
  return groups.sort();
}

/** Every pair of the given people, linked with the given weight. */
function web(ids, weight = 1) {
  const out = [];
  for (let i = 0; i < ids.length; i++) {
    for (let j = i + 1; j < ids.length; j++) out.push({ a: ids[i], b: ids[j], weight });
  }
  return out;
}

/** A small deterministic random number generator, so the random graphs are the same every run. */
function seeded(seed) {
  let state = seed;
  return () => {
    state = (state * 1103515245 + 12345) % 2147483648;
    return state / 2147483648;
  };
}

test('nobody has more lines than the budget', () => {
  const random = seeded(7);
  for (let round = 0; round < 20; round++) {
    const ids = Array.from({ length: 25 }, (_, i) => `p${i}`);
    const edges = web(ids)
      .filter(() => random() < 0.25)
      .map((edge) => ({ ...edge, weight: 1 + Math.floor(random() * 4) }));
    const kept = backbone(edges, BACKBONE_PER_PERSON);
    for (const id of ids) {
      const lines = kept.filter((edge) => edge.a === id || edge.b === id).length;
      assert.ok(lines <= BACKBONE_PER_PERSON, `round ${round}: ${id} has ${lines} lines`);
    }
  }
});

test('a hub tied to everyone draws no more lines than anyone else', () => {
  const edges = Array.from({ length: 10 }, (_, i) => ({ a: 'hub', b: `p${i}`, weight: 3 }));
  const kept = backbone(edges, BACKBONE_PER_PERSON);
  assert.equal(kept.length, BACKBONE_PER_PERSON);
});

test('a song twenty people stood behind no longer makes a hairball', () => {
  const ids = Array.from({ length: 20 }, (_, i) => `fan${i}`);
  const all = web(ids);
  const kept = backbone(all, BACKBONE_PER_PERSON);
  assert.equal(all.length, 190);
  assert.ok(kept.length <= (20 * BACKBONE_PER_PERSON) / 2, `${kept.length} links kept`);
  for (const id of ids) assert.ok(kept.some((edge) => edge.a === id || edge.b === id), `${id} lost every link`);
});

test('the strongest links win the budget', () => {
  // ana has five friends; only the heavy links should survive her budget of two.
  const edges = [
    { a: 'ana', b: 'b1', weight: 1 },
    { a: 'ana', b: 'b2', weight: 3 },
    { a: 'ana', b: 'b3', weight: 1 },
    { a: 'ana', b: 'b4', weight: 3 },
    { a: 'ana', b: 'b5', weight: 1 },
    // The light ones' other ends are connected elsewhere, so the forest does not need them.
    ...web(['b1', 'b2', 'b3', 'b4', 'b5'], 2),
  ];
  const kept = backbone(edges, 2);
  const anas = kept.filter((edge) => edge.a === 'ana');
  assert.deepEqual(anas.map((edge) => edge.b).sort(), ['b2', 'b4']);
});

test('a link the screen insists on is kept whatever the budget', () => {
  const all = web(Array.from({ length: 12 }, (_, i) => `p${i}`));
  const wanted = all.find((edge) => edge.a === 'p10' && edge.b === 'p11');
  const kept = backbone(all, 1, (edge) => edge === wanted);
  assert.ok(kept.includes(wanted));
});

test('a small graph comes back whole', () => {
  const edges = [
    { a: 'ana', b: 'ben', weight: 1 },
    { a: 'ben', b: 'cleo', weight: 2 },
    { a: 'cleo', b: 'ana', weight: 1 },
    { a: 'cleo', b: 'dan', weight: 1 },
  ];
  assert.deepEqual(backbone(edges, 3), edges);
});

test('the backbone does not depend on the order the links arrive in', () => {
  const random = seeded(3);
  const ids = Array.from({ length: 15 }, (_, i) => `p${i}`);
  const edges = web(ids).map((edge) => ({ ...edge, weight: 1 + Math.floor(random() * 2) }));
  const shuffled = [...edges].reverse();
  const key = (list) => list.map((edge) => `${edge.a}-${edge.b}`).sort();
  assert.deepEqual(key(backbone(shuffled, BACKBONE_PER_PERSON)), key(backbone(edges, BACKBONE_PER_PERSON)));
});

/** A taste map of the given links and songs. */
function mapOf(edges, songs) {
  return { edges, songs };
}

const firstSong = { trackId: 'first', supporters: ['ana', 'ben'], downvoters: [] };

test('a new downvote that removes a link cuts it, with the song', () => {
  const before = mapOf([{ a: 'ana', b: 'ben', weight: 1 }], [firstSong]);
  const after = mapOf([], [firstSong, { trackId: 'next', supporters: ['ana'], downvoters: ['ben'] }]);
  assert.deepEqual(dislikes(before, after), [{ a: 'ana', b: 'ben', trackId: 'next', kind: 'cut' }]);
});

test('a new downvote that only weakens a strong link shakes it', () => {
  const before = mapOf([{ a: 'ana', b: 'ben', weight: 3 }], [firstSong]);
  const after = mapOf([{ a: 'ana', b: 'ben', weight: 2 }], [firstSong, { trackId: 'next', supporters: ['ana'], downvoters: ['ben'] }]);
  assert.deepEqual(dislikes(before, after), [{ a: 'ana', b: 'ben', trackId: 'next', kind: 'shudder' }]);
});

test('a link that runs out of time goes quietly', () => {
  const before = mapOf([{ a: 'ana', b: 'ben', weight: 0.55 }], [firstSong]);
  const after = mapOf([], [firstSong]);
  assert.deepEqual(dislikes(before, after), []);
});

test('a downvote that was already there is not news', () => {
  const old = { trackId: 'next', supporters: ['ana'], downvoters: ['ben'] };
  const before = mapOf([{ a: 'ana', b: 'ben', weight: 1 }], [firstSong, old]);
  const after = mapOf([], [firstSong, old]);
  assert.deepEqual(dislikes(before, after), []);
});

test('a downvote by someone not on the link changes nothing for it', () => {
  const before = mapOf([{ a: 'ana', b: 'ben', weight: 1 }], [firstSong]);
  const after = mapOf([], [firstSong, { trackId: 'next', supporters: ['ana'], downvoters: ['cleo'] }]);
  assert.deepEqual(dislikes(before, after), []);
});

test('either end may be the one who voted down', () => {
  const before = mapOf([{ a: 'ana', b: 'ben', weight: 1 }], [firstSong]);
  const after = mapOf([], [firstSong, { trackId: 'bens', supporters: ['ben'], downvoters: ['ana'] }]);
  assert.deepEqual(dislikes(before, after), [{ a: 'ana', b: 'ben', trackId: 'bens', kind: 'cut' }]);
});

test('the first map is not news', () => {
  assert.deepEqual(dislikes(null, mapOf([], [{ trackId: 'next', supporters: ['ana'], downvoters: ['ben'] }])), []);
});

test('people are drawn by the room each one has', () => {
  // A full HD wall with a handful of guests: about life size.
  const few = fitScale(1920, 1080, 8);
  assert.ok(few > 0.9 && few <= FIT_MAX, `${few}`);
  // The same wall with a crowd draws everyone smaller, down to the floor.
  assert.ok(fitScale(1920, 1080, 30) < few);
  assert.equal(fitScale(1920, 1080, 500), FIT_MIN);
  // A bigger screen draws the same crowd bigger, up to the ceiling.
  assert.ok(fitScale(3840, 2160, 30) > fitScale(1920, 1080, 30));
  assert.equal(fitScale(3840, 2160, 1), FIT_MAX);
  // Not measured yet, or nobody there: no change.
  assert.equal(fitScale(0, 0, 5), 1);
  assert.equal(fitScale(1920, 1080, 0), FIT_MAX);
});

test("the requester's group circles them instead of leaning off to one side", () => {
  const wide = { width: 1600, height: 900 };
  const ids = ['req', 'g1', 'g2', 'g3', 'g4', 'g5', 'g6', 'x1', 'x2', 'x3'];
  const layout = ids.map((id) => ({ id, ...seedPosition(id, wide.width, wide.height), vx: 0, vy: 0 }));
  const centre = layout[0];
  centre.centre = true;
  const group = layout.slice(1, 7);
  for (const node of group) node.front = true;
  const edges = group.map((node) => ({ a: 'req', b: node.id, weight: 2 }));

  for (let i = 0; i < 1500; i++) step(layout, edges, wide.width, wide.height, 0.4);

  // Drawn round the middle of the screen, not off to one side: their average
  // sits near the requester, and they reach round more than half of it.
  const shown = group.map((node) => projected(node, 0.4, wide.width, wide.height));
  const mean = shown.reduce((sum, p) => ({ x: sum.x + p.x / shown.length, y: sum.y + p.y / shown.length }), { x: 0, y: 0 });
  const off = Math.hypot(mean.x - wide.width / 2, mean.y - wide.height / 2);
  assert.ok(off < 120, `the group's middle is ${Math.round(off)} px off the requester`);

  const angles = shown.map((p) => Math.atan2(p.y - wide.height / 2, p.x - wide.width / 2)).sort((a, b) => a - b);
  const gaps = angles.map((a, i) => (i ? a - angles[i - 1] : a + 2 * Math.PI - angles.at(-1)));
  assert.ok(Math.max(...gaps) < Math.PI, `the group leaves a gap of ${Math.round((Math.max(...gaps) * 180) / Math.PI)}° round the requester`);
});
