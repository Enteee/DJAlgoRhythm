// The 2D canvas helpers the canvas looks share: colours from the cover's
// palette, and the dim ground every look paints first.

/** The wall's dark ground, a touch blue like the panels. */
export const BACKGROUND = [15, 17, 21];

/** CSS colour from a palette entry, at an alpha. */
export function rgba([r, g, b], alpha) {
  return `rgba(${Math.round(r)},${Math.round(g)},${Math.round(b)},${alpha})`;
}

/** Linear blend between two palette colours. */
export function mixColour(a, b, t) {
  return [0, 1, 2].map((c) => a[c] + (b[c] - a[c]) * t);
}

/** A colour at position t (0-1) along the palette, wrapping round. */
export function along(palette, t) {
  const scaled = (((t % 1) + 1) % 1) * palette.length;
  const i = Math.floor(scaled);
  return mixColour(palette[i], palette[(i + 1) % palette.length], scaled - i);
}

/** Paints the dark ground plus a soft glow of the first colour that breathes with the bass. */
export function ground(context, width, height, palette, bass) {
  context.globalCompositeOperation = 'source-over';
  context.fillStyle = `rgb(${BACKGROUND.join()})`;
  context.fillRect(0, 0, width, height);

  const glow = context.createRadialGradient(
    width / 2,
    height / 2,
    0,
    width / 2,
    height / 2,
    Math.max(width, height) * 0.6,
  );
  glow.addColorStop(0, rgba(palette[0], 0.18 + 0.12 * bass));
  glow.addColorStop(1, rgba(palette[0], 0));
  context.fillStyle = glow;
  context.fillRect(0, 0, width, height);
}

/**
 * The mean of a slice of the spectrum, 0-1: the share of the bands from
 * `from` to `to` (both 0-1 of the range).
 */
export function slice(spectrum, from, to) {
  const start = Math.floor(from * spectrum.length);
  const end = Math.max(start + 1, Math.floor(to * spectrum.length));
  let sum = 0;
  for (let i = start; i < end; i++) sum += spectrum[i];
  return sum / (end - start);
}

/** Pushes a colour away from grey, so pale covers still give a vivid wall. */
export function vivid([r, g, b], amount = 1.8) {
  const mean = (r + g + b) / 3;
  return [r, g, b].map((c) => Math.max(0, Math.min(255, mean + (c - mean) * amount)));
}
