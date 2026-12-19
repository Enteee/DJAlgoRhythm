import assert from 'node:assert/strict';
import test from 'node:test';

import { crewColor, crewLabelAt, edgeKey, turned, MARGIN_X, newEdges, seedPosition, settle } from './constellation.js';

const WIDTH = 400;
const HEIGHT = 300;

/** Nodes at their seed positions, at rest. */
function nodes(...ids) {
  return ids.map((id) => ({ id, ...seedPosition(id, WIDTH, HEIGHT), vx: 0, vy: 0 }));
}

function distance(a, b) {
  return Math.hypot(a.x - b.x, a.y - b.y);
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

test('whoever is behind the playing song drifts to the middle', () => {
  const layout = nodes('ana', 'ben', 'cleo', 'dan', 'eva');
  const edges = [
    { a: 'ana', b: 'ben', weight: 1 },
    { a: 'ben', b: 'cleo', weight: 1 },
    { a: 'cleo', b: 'dan', weight: 1 },
    { a: 'dan', b: 'eva', weight: 1 },
  ];
  layout.find((node) => node.id === 'eva').glow = true;

  settle(layout, edges, WIDTH, HEIGHT);

  const middle = { x: WIDTH / 2, y: HEIGHT / 2 };
  const eva = layout.find((node) => node.id === 'eva');
  for (const node of layout) {
    if (node !== eva) assert.ok(distance(eva, middle) <= distance(node, middle), `eva should be nearer the middle than ${node.id}`);
  }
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

test('a crew name needs two of its members on screen and sits above them', () => {
  const layout = nodes('ana', 'ben');

  assert.equal(crewLabelAt(layout, ['ana', 'zoe']), null);

  const label = crewLabelAt(layout, ['ana', 'ben']);
  assert.ok(label.y < Math.min(layout[0].y, layout[1].y), 'the name should sit above both dots');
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
