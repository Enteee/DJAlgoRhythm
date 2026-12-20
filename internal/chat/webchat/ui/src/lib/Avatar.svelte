<script>
  // Someone's face in the room: their finger drawing on a round piece of
  // paper, or, without one, the first letter of their name on their own mark.
  // Pen 0 draws in the person's mark, the same gradient as their name.
  //
  // animate draws the strokes in one after the other (the big screen, the
  // first time a drawing appears); wobble makes the lines boil gently, like a
  // hand-drawn cartoon (the big screen only: it costs a filter per avatar).
  import { decode, GRID, PAPER, PENS, strokeLength, toPath, WIDTHS } from './drawing.js';
  import { markOf } from './mark.js';
  import { onFrame } from './frame.js';

  let {
    userId,
    name = '',
    drawing = null,
    size = '2rem',
    // px sizes it in user units instead, for an avatar inside another SVG
    // (the constellation), where CSS sizes do not apply.
    px = undefined,
    animate = false,
    wobble = false,
    title = undefined,
    // picture is an image to show instead (the bot's own face).
    picture = '',
  } = $props();

  const uid = $props.id();
  const strokes = $derived(decode(drawing));
  // Nobody known (a skeleton): grey rather than some stranger's colours.
  const SKELETON = { from: '#9aa3b2', to: '#5d6573', angle: 135 };
  const mark = $derived(userId ? markOf(userId) : SKELETON);
  const initial = $derived((name.trim()[0] ?? '?').toUpperCase());

  /** Seconds the draw-in spends per grid unit of line, and at most overall. */
  const DRAW_PER_UNIT = 0.004;
  const DRAW_MAX = 3;

  // Each stroke starts when the one before it is done, so the whole figure
  // takes at most DRAW_MAX seconds however much was drawn.
  const timing = $derived.by(() => {
    const lengths = strokes.map((s) => strokeLength(s.p));
    const total = lengths.reduce((a, b) => a + b, 0) * DRAW_PER_UNIT;
    const scale = total > DRAW_MAX ? DRAW_MAX / total : 1;
    let at = 0;
    return lengths.map((length) => {
      const duration = length * DRAW_PER_UNIT * scale;
      const start = at;
      at += duration;
      return { start, duration };
    });
  });

  // The boil: four noise seeds in turn over 0.7 s, set from the page's one
  // frame loop (an SMIL <animate> kept its own timeline running).
  const BOIL_SEEDS = 4;
  const BOIL_MS = 700;
  /** @type {SVGFETurbulenceElement | undefined} */
  let noise = $state();
  $effect(() => {
    if (!wobble || !noise) return undefined;
    let seed = 0;
    return onFrame((now) => {
      const next = 1 + (Math.floor((now / BOIL_MS) * BOIL_SEEDS) % BOIL_SEEDS);
      if (next !== seed) {
        seed = next;
        noise?.setAttribute('seed', String(seed));
      }
    });
  });
</script>

<svg
  class="avatar"
  viewBox="0 0 {GRID} {GRID}"
  width={px}
  height={px}
  style:width={px === undefined ? size : null}
  style:height={px === undefined ? size : null}
  role={title ? 'img' : undefined}
  aria-label={title}
  aria-hidden={title ? undefined : 'true'}
>
  <defs>
    <linearGradient
      id="mark-{uid}"
      gradientUnits="userSpaceOnUse"
      x1="0"
      y1="0"
      x2={GRID}
      y2="0"
      gradientTransform="rotate({mark.angle - 90} {GRID / 2} {GRID / 2})"
    >
      <stop offset="0" stop-color={mark.from} />
      <stop offset="1" stop-color={mark.to} />
    </linearGradient>
    <clipPath id="round-{uid}">
      <circle cx={GRID / 2} cy={GRID / 2} r={GRID / 2} />
    </clipPath>
    {#if wobble}
      <filter id="boil-{uid}">
        <feTurbulence bind:this={noise} type="fractalNoise" baseFrequency="0.035" numOctaves="1" seed="1" />
        <feDisplacementMap in="SourceGraphic" scale="5" />
      </filter>
    {/if}
  </defs>

  {#if picture}
    <image
      href={picture}
      x="0"
      y="0"
      width={GRID}
      height={GRID}
      clip-path="url(#round-{uid})"
      preserveAspectRatio="xMidYMid slice"
    />
  {:else if strokes.length > 0}
    <g clip-path="url(#round-{uid})">
      <circle cx={GRID / 2} cy={GRID / 2} r={GRID / 2} fill={PAPER} />
      <g filter={wobble ? `url(#boil-${uid})` : undefined}>
        {#each strokes as stroke, index (index)}
          <path
            d={toPath(stroke.p)}
            fill="none"
            stroke={stroke.c === 0 ? `url(#mark-${uid})` : PENS[stroke.c]}
            stroke-width={WIDTHS[stroke.w]}
            stroke-linecap="round"
            stroke-linejoin="round"
            pathLength={animate ? 1 : undefined}
            class:drawing-in={animate}
            style:animation-delay={animate ? `${timing[index].start}s` : undefined}
            style:animation-duration={animate ? `${Math.max(0.05, timing[index].duration)}s` : undefined}
          />
        {/each}
      </g>
    </g>
  {:else}
    <circle cx={GRID / 2} cy={GRID / 2} r={GRID / 2} fill="url(#mark-{uid})" />
    <text x={GRID / 2} y={GRID / 2} class="initial">{initial}</text>
  {/if}
</svg>

<style>
  .avatar {
    flex: none;
    display: inline-block;
    vertical-align: middle;
    border-radius: 50%;
    overflow: visible;
  }

  .initial {
    font-size: 140px;
    font-weight: 800;
    fill: #10131a;
    text-anchor: middle;
    dominant-baseline: central;
  }

  /* pathLength="1": the dash is the whole line, slid in from nothing. */
  .drawing-in {
    stroke-dasharray: 1;
    stroke-dashoffset: 1;
    animation-name: draw-in;
    animation-timing-function: ease-out;
    animation-fill-mode: forwards;
  }

  @keyframes draw-in {
    to {
      stroke-dashoffset: 0;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .drawing-in {
      animation: none;
      stroke-dashoffset: 0;
    }
  }
</style>
