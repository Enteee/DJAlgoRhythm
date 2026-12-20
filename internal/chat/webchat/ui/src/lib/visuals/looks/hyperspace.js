// Hyperspace: stars streaming out of the middle at you. The bass sets the
// speed; a beat throws everything into warp -- the stars stretch into long
// streaks, thicken and brighten, and light flashes out of the middle -- and
// the warp holds a moment before it settles. Every star twinkles on its own
// rhythm, deeper the more treble there is, and on bright highs some flare
// into four-pointed sparkles.
import { along, ground, rgba, vivid } from '../canvas.js';
import { kickLevel } from '../kick.js';

/** The steps streaks are grouped by: colours along the palette, and brightness. */
const STREAK_COLOURS = 24;
const STREAK_ALPHAS = 16;

/** Stars are thin lines; three quarters of the pixels keep them crisp. */
export const HYPERSPACE_SCALE = 0.75;
const STARS = 420;
/** Closest a star comes before it starts again far away. */
const NEAREST = 0.02;
/** Depth per second: cruising, the bass on top, the warp on top of that. */
const CRUISE = 0.12;
const RUSH = 1.2;
const WARP = 4.5;
/** How much longer than their step the streaks are drawn at full warp. */
const STREAK = 22;
/** Seconds for the warp to fall to a third after a beat: long enough to see. */
const WARP_FADE = 0.6;
/** How bright the flash out of the middle is at full warp. */
const FLASH = 0.45;
/** Twinkle: the slowest and fastest a star pulses, in cycles per second. */
const TWINKLE_MIN_HZ = 1.5;
const TWINKLE_MAX_HZ = 6;
/** How far a star dims at the bottom of its twinkle, with no treble and with full treble. */
const TWINKLE_QUIET = 0.35;
const TWINKLE_LOUD = 0.9;
/** Treble above this lets stars flare; the top of a twinkle past SPARK_AT flares. */
const SPARK_TREBLE = 0.2;
const SPARK_AT = 0.97;
/** The drawing is sized for a screen this tall and scaled to the real one. */
const DESIGN_HEIGHT = 800;

/**
 * A star somewhere in the box in front of the screen, at a depth, with its
 * own twinkle.
 *
 * @param {() => number} random 0-1
 * @param {number} z depth, 1 is farthest
 */
export function newStar(random, z = random()) {
  return {
    x: random() * 2 - 1,
    y: random() * 2 - 1,
    z: Math.max(NEAREST, z),
    colour: random(),
    phase: random() * Math.PI * 2,
    rate: TWINKLE_MIN_HZ + random() * (TWINKLE_MAX_HZ - TWINKLE_MIN_HZ),
  };
}

/**
 * Moves every star `distance` closer, sending those that passed the screen
 * back to the far end with new positions.
 */
export function stepStars(stars, distance, random) {
  for (let i = 0; i < stars.length; i++) {
    stars[i].z -= distance;
    if (stars[i].z <= NEAREST) stars[i] = newStar(random, 1);
  }
}

/** Where a star lands on a width × height screen, perspective from the middle. */
export function project(star, z, width, height) {
  const focal = Math.min(width, height) * 0.5;
  return [width / 2 + (star.x / z) * focal, height / 2 + (star.y / z) * focal];
}

/**
 * The warp, 0-1: full on a beat, then fading over WARP_FADE rather than
 * with the beat's own quick pulse, so it can be seen.
 *
 * @param {number} previous last frame's warp
 * @param {number} pulse the scene's pulse, 1 on a beat
 * @param {number} dt seconds since last frame
 */
export function warpLevel(previous, pulse, dt) {
  return kickLevel(previous, pulse, dt, WARP_FADE);
}

/**
 * Where a star is in its twinkle at clock seconds: 1 at the top, and at the
 * bottom down to 1 - depth, deeper with more treble. Returns the brightness
 * and the raw wave (0-1), whose top decides a sparkle.
 *
 * @returns {{brightness: number, wave: number}}
 */
export function twinkle(star, clock, high) {
  const wave = 0.5 + 0.5 * Math.sin(star.phase + clock * star.rate * Math.PI * 2);
  const depth = TWINKLE_QUIET + (TWINKLE_LOUD - TWINKLE_QUIET) * Math.min(1, high * 1.5);

  return { brightness: 1 - depth * (1 - wave), wave };
}

/** Hyperspace, drawn on a 2D canvas. */
export function hyperspaceRenderer(canvas) {
  const context = canvas.getContext('2d');
  if (!context) return null;

  const stars = Array.from({ length: STARS }, () => newStar(Math.random));
  let warp = 0;
  // Its own clock: the twinkle keeps time, not the music's pace.
  let clock = 0;

  return {
    scale: HYPERSPACE_SCALE,

    /** @param {import('../renderers.js').Scene} scene */
    draw({ palette, dt, bass, high, pulse }) {
      const { width, height } = canvas;
      const unit = height / DESIGN_HEIGHT;
      clock += dt;
      warp = warpLevel(warp, pulse, dt);

      ground(context, width, height, palette, bass * 0.5);
      context.globalCompositeOperation = 'lighter';

      // The flash: light bursting out of the middle as the warp kicks in.
      if (warp > 0.02) {
        const flash = context.createRadialGradient(
          width / 2,
          height / 2,
          0,
          width / 2,
          height / 2,
          Math.max(width, height) * 0.5,
        );
        const light = vivid(along(palette, 0.5));
        flash.addColorStop(0, rgba(light, FLASH * warp));
        flash.addColorStop(1, rgba(light, 0));
        context.fillStyle = flash;
        context.fillRect(0, 0, width, height);
      }

      const distance = dt * (CRUISE + RUSH * bass + WARP * warp);
      stepStars(stars, distance, Math.random);

      context.lineCap = 'round';
      const tail = distance * (1 + STREAK * warp) + 0.004;

      // Streaks of a near colour, brightness and width are stroked together,
      // one path each: 420 strokes with a colour string each, every frame,
      // cost more than everything else here. The steps are finer than the eye.
      /** @type {Map<number, {colour: number, alpha: number, width: number, lines: number[]}>} */
      const groups = new Map();
      const sparks = [];
      for (const star of stars) {
        const [x, y] = project(star, star.z, width, height);
        const [tx, ty] = project(star, star.z + tail, width, height);
        const near = 1 - star.z;
        const { brightness, wave } = twinkle(star, clock, high);
        // The warp lifts every star towards full brightness, twinkle or not.
        const alpha = Math.min(1, (0.3 + 0.7 * near) * (brightness + (1 - brightness) * warp) + 0.3 * warp);
        const lineWidth = (0.8 + 2.6 * near * near) * (1 + 1.5 * warp) * unit;

        const colourStep = Math.round(star.colour * STREAK_COLOURS) % STREAK_COLOURS;
        const alphaStep = Math.round(alpha * STREAK_ALPHAS);
        const widthStep = Math.max(1, Math.round(lineWidth * 2));
        const key = (colourStep * (STREAK_ALPHAS + 1) + alphaStep) * 1024 + widthStep;
        let group = groups.get(key);
        if (!group) {
          group = { colour: colourStep / STREAK_COLOURS, alpha: alphaStep / STREAK_ALPHAS, width: widthStep / 2, lines: [] };
          groups.set(key, group);
        }
        group.lines.push(tx, ty, x, y);

        // On bright highs, a star at the top of its twinkle flares.
        if (high > SPARK_TREBLE && wave > SPARK_AT && near > 0.25) sparks.push({ star, x, y, near });
      }

      for (const group of groups.values()) {
        context.strokeStyle = rgba(along(palette, group.colour), group.alpha);
        context.lineWidth = group.width;
        context.beginPath();
        for (let i = 0; i < group.lines.length; i += 4) {
          context.moveTo(group.lines[i], group.lines[i + 1]);
          context.lineTo(group.lines[i + 2], group.lines[i + 3]);
        }
        context.stroke();
      }

      for (const { star, x, y, near } of sparks) {
        const arm = (3 + 9 * near) * (0.5 + high) * unit;
        context.strokeStyle = rgba(vivid(along(palette, star.colour)), Math.min(1, 0.5 + high));
        context.lineWidth = 1.2 * unit;
        context.beginPath();
        context.moveTo(x - arm, y);
        context.lineTo(x + arm, y);
        context.moveTo(x, y - arm);
        context.lineTo(x, y + arm);
        context.stroke();
      }
    },

    destroy() {},
  };
}
