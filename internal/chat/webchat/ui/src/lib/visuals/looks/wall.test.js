import assert from 'node:assert/strict';
import test from 'node:test';

import { fieldCentre, luma, paintWall, WALL_FIELDS, WALL_MAX_LUMA, WALL_SHARE, wallTone, walled } from './wall.js';

/** A cover's palette, as palette.js gives it. */
const PALETTE = [
  [196, 30, 45],
  [24, 120, 64],
  [232, 178, 72],
  [255, 236, 210],
];

test('the wall stays dark however pale the cover, and keeps its colour', () => {
  for (const colour of [[255, 255, 255], [250, 240, 80], [30, 200, 255], ...PALETTE]) {
    const tone = wallTone(colour, [0, 0, 0]);
    assert.ok(luma(tone) <= WALL_MAX_LUMA + 1e-9, `${colour} gave a wall of ${luma(tone)}`);
    assert.ok(luma(tone) <= luma(colour) * WALL_SHARE + 1e-9);
    // The same hue: every channel scaled alike.
    const share = tone[0] / colour[0];
    for (let c = 1; c < 3; c++) assert.ok(Math.abs(tone[c] / colour[c] - share) < 1e-9);
  }
});

test("the wall keeps the cover's colours: a red cover gives a red wall", () => {
  const [red, green] = PALETTE.map((colour) => wallTone(colour, [0, 0, 0]));
  assert.ok(red[0] > red[1] * 3 && red[0] > red[2] * 3, `red ${red}`);
  assert.ok(green[1] > green[0] * 2 && green[1] > green[2], `green ${green}`);
});

test('the fields wander the wall and never leave it', () => {
  const centre = [0, 0];
  for (const field of WALL_FIELDS) {
    const seen = new Set();
    for (let time = 0; time < 200; time += 0.5) {
      fieldCentre(field, time, centre);
      for (const v of centre) assert.ok(v > 0 && v < 1, `${v} at ${time}`);
      seen.add(`${Math.round(centre[0] * 4)},${Math.round(centre[1] * 4)}`);
    }
    assert.ok(seen.size >= 8, `a field kept to ${seen.size} places`);
  }
});

/** A 2D context that records what is drawn. */
function recorder() {
  const calls = [];
  const gradient = { stops: [], addColorStop(t, colour) { this.stops.push([t, colour]); } };
  return {
    calls,
    globalCompositeOperation: 'source-over',
    globalAlpha: 1,
    fillRect: (...args) => calls.push(['fillRect', ...args]),
    drawImage: (...args) => calls.push(['drawImage', args.length]),
    createRadialGradient: () => gradient,
    set fillStyle(value) { calls.push(['fill', typeof value === 'string' ? value : 'gradient']); },
    get fillStyle() { return ''; },
    set imageSmoothingEnabled(_) {},
    gradient,
  };
}

test('the wall is painted opaque, each field over it where brighter', () => {
  const context = recorder();
  paintWall(context, 96, 54, PALETTE, 3, 0.5);
  assert.equal(context.calls.filter(([kind]) => kind === 'fillRect').length, 1 + WALL_FIELDS.length);
  assert.ok(context.gradient.stops.every(([, colour]) => colour.endsWith(',1)')), 'opaque stops, so lighten is a max');
  assert.equal(context.globalCompositeOperation, 'source-over', 'put back');
});

test('a 2D look gets the wall laid over it after its own frame, lightened', () => {
  const main = recorder();
  const small = recorder();
  const canvas = {
    width: 320,
    height: 180,
    getContext: () => main,
    ownerDocument: { createElement: () => ({ width: 0, height: 0, getContext: () => small }) },
  };
  const order = [];
  let modeAtWall = '';
  main.drawImage = () => {
    modeAtWall = main.globalCompositeOperation;
    order.push('wall');
  };
  const renderer = walled(() => ({ scale: 0.5, draw: () => order.push('look'), destroy() {} }))(canvas);
  renderer.draw({ palette: PALETTE.map((colour) => [...colour]), time: 1, bass: 0.2 });
  assert.deepEqual(order, ['look', 'wall']);
  assert.equal(modeAtWall, 'lighten');
  assert.equal(main.globalCompositeOperation, 'source-over');
  assert.equal(renderer.scale, 0.5);

  assert.equal(walled(() => null)(canvas), null, 'a look that cannot run stays null');
});
