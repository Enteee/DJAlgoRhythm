// One animation frame loop for the whole page.
//
// Every part of the big screen that moves (the background, the graph, the
// progress bar, the lyrics) used to run its own requestAnimationFrame loop,
// and several wrote Svelte state every frame, so the page re-rendered once
// per loop per frame. Now they all run from this one loop, and they write
// to the page themselves (a canvas, a style) or to state only when what it
// shows changes.

/** @type {Set<(now: number) => void>} */
const subscribers = new Set();
let request = 0;

function loop(now) {
  request = requestAnimationFrame(loop);
  for (const subscriber of subscribers) {
    try {
      subscriber(now);
    } catch (error) {
      // One part failing must not stop the others moving.
      console.error(error);
    }
  }
}

/**
 * Calls fn(now) once per animation frame until the returned function is
 * called. The loop runs only while someone is subscribed.
 *
 * @param {(now: number) => void} fn
 * @returns {() => void}
 */
export function onFrame(fn) {
  subscribers.add(fn);
  if (!request && typeof requestAnimationFrame !== 'undefined') request = requestAnimationFrame(loop);

  return () => {
    subscribers.delete(fn);
    if (subscribers.size === 0 && request) {
      cancelAnimationFrame(request);
      request = 0;
    }
  };
}
