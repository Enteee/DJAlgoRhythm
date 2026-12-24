// Android's captive portal sheet is a system app that wraps the page in its
// own pull-to-refresh, and that ignores touch-action and overscroll-behavior:
// a finger moving down anywhere (a stroke on the drawing pad, a flick through
// the chat) reloaded the page. It only fires while the page sits at its very
// top, so the chat keeps the page one pixel down: a little taller than the
// screen (html.hold-top in app.css), scrolled down a pixel, and put back there
// whenever it reaches the top.

/** How far down the page is held, in CSS pixels. */
export const HOLD_PX = 1;

/**
 * Holds the page off its very top until the returned function is called.
 *
 * @param {Window} win
 * @returns {() => void} undoes it
 */
export function holdOffTop(win = window) {
  const root = win.document.documentElement;
  root.classList.add('hold-top');
  const hold = () => {
    if (win.scrollY < HOLD_PX) win.scrollTo(0, HOLD_PX);
  };
  hold();
  win.addEventListener('scroll', hold, { passive: true });

  return () => {
    win.removeEventListener('scroll', hold);
    root.classList.remove('hold-top');
  };
}
