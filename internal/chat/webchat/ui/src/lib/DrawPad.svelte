<script>
  // Where someone draws themselves with a finger. SVG rather than a canvas:
  // what is drawn here is exactly what everyone else sees (Avatar.svelte),
  // stroke for stroke. Points land on drawing.js's grid and are thinned
  // while drawing and simplified when the finger lifts.
  //
  // touch-action: none and pointer capture keep a stroke from scrolling the
  // page or the dialog behind it.
  import { t } from './i18n.svelte.js';
  import {
    farEnough,
    GRID,
    MAX_POINTS,
    MAX_STROKES,
    PAPER,
    PENS,
    pointCount,
    simplify,
    snap,
    toPath,
    WIDTHS,
  } from './drawing.js';
  import { markOf } from './mark.js';

  let { strokes = $bindable([]), userId = '' } = $props();

  let pen = $state(0);
  let width = $state(0);
  /** The stroke being drawn, or null. */
  let current = $state(null);
  /** @type {SVGSVGElement | undefined} */
  let pad = $state();

  const uid = $props.id();
  const mark = $derived(markOf(userId));
  const full = $derived(strokes.length >= MAX_STROKES || pointCount(strokes) >= MAX_POINTS);

  /** A pointer position on the grid. */
  function gridPoint(event) {
    const box = pad.getBoundingClientRect();
    return [snap(((event.clientX - box.left) / box.width) * GRID), snap(((event.clientY - box.top) / box.height) * GRID)];
  }

  function down(event) {
    if (full || !event.isPrimary) return;
    event.preventDefault();
    pad.setPointerCapture(event.pointerId);
    const [x, y] = gridPoint(event);
    current = { c: pen, w: width, p: [x, y] };
  }

  function move(event) {
    if (!current) return;
    const [x, y] = gridPoint(event);
    if (farEnough(current.p, x, y) && pointCount(strokes) + current.p.length / 2 < MAX_POINTS) {
      current.p = [...current.p, x, y];
    }
  }

  function up() {
    if (!current) return;
    strokes = [...strokes, { ...current, p: simplify(current.p) }];
    current = null;
  }

  function stroke(c) {
    return c === 0 ? `url(#pad-mark-${uid})` : PENS[c];
  }
</script>

<div class="drawpad">
  <svg
    bind:this={pad}
    class="pad"
    viewBox="0 0 {GRID} {GRID}"
    role="img"
    aria-label={t('drawing.label')}
    onpointerdown={down}
    onpointermove={move}
    onpointerup={up}
    onpointercancel={up}
  >
    <defs>
      <linearGradient
        id="pad-mark-{uid}"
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
    </defs>
    <circle cx={GRID / 2} cy={GRID / 2} r={GRID / 2} fill={PAPER} />
    {#if strokes.length === 0 && !current}
      <!-- A head to start from; it is not part of the drawing. -->
      <circle class="hint" cx={GRID / 2} cy="78" r="34" />
      <text class="hint-text" x={GRID / 2} y="190">{t('drawing.prompt')}</text>
    {/if}
    {#each [...strokes, ...(current ? [current] : [])] as s, index (index)}
      <path
        d={toPath(s.p)}
        fill="none"
        stroke={stroke(s.c)}
        stroke-width={WIDTHS[s.w]}
        stroke-linecap="round"
        stroke-linejoin="round"
      />
    {/each}
  </svg>

  <div class="tools">
    <div class="pens" role="radiogroup" aria-label={t('drawing.pens')}>
      {#each PENS as color, index (index)}
        <button
          type="button"
          role="radio"
          aria-checked={pen === index}
          aria-label={index === 0 ? t('drawing.myColour') : t('drawing.pen', { number: index })}
          class="pen"
          class:on={pen === index}
          style:background={index === 0 ? `linear-gradient(${mark.angle}deg, ${mark.from}, ${mark.to})` : color}
          onclick={() => (pen = index)}
        ></button>
      {/each}
    </div>
    <div class="actions">
      <button
        type="button"
        class="width"
        aria-label={width === 0 ? t('drawing.thick') : t('drawing.thin')}
        title={width === 0 ? t('drawing.thick') : t('drawing.thin')}
        onclick={() => (width = width === 0 ? 1 : 0)}
      >
        <span class="line" style:height="{width === 0 ? 3 : 7}px"></span>
      </button>
      <button type="button" disabled={strokes.length === 0} onclick={() => (strokes = strokes.slice(0, -1))}>
        {t('drawing.undo')}
      </button>
      <button type="button" disabled={strokes.length === 0} onclick={() => (strokes = [])}>
        {t('drawing.clear')}
      </button>
    </div>
  </div>
  {#if full}
    <p class="full" role="status">{t('drawing.full')}</p>
  {/if}
</div>

<style>
  .drawpad {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    align-items: center;
  }

  .pad {
    /* Shrinks on a short screen too, so the labels and buttons still fit. */
    width: min(15rem, 70vw, 34dvh);
    flex: none;
    aspect-ratio: 1;
    touch-action: none;
    user-select: none;
    -webkit-user-select: none;
    border-radius: 50%;
    box-shadow: 0 0.3rem 1rem rgb(0 0 0 / 40%);
    cursor: crosshair;
  }

  .hint {
    fill: none;
    stroke: rgb(0 0 0 / 14%);
    stroke-width: 3;
    stroke-dasharray: 6 8;
  }

  .hint-text {
    fill: rgb(0 0 0 / 35%);
    font-size: 18px;
    text-anchor: middle;
  }

  .tools {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    align-items: center;
  }

  .pens {
    display: flex;
    gap: 0.3rem;
    flex-wrap: wrap;
    justify-content: center;
  }

  .pen {
    width: 1.6rem;
    height: 1.6rem;
    border-radius: 50%;
    border: 2px solid var(--line);
    padding: 0;
  }

  .pen.on {
    border-color: var(--fg);
    box-shadow: 0 0 0 2px var(--accent);
  }

  .actions {
    display: flex;
    gap: 0.35rem;
  }

  .actions button {
    background: var(--panel);
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 0.25rem 0.7rem;
    font-size: 0.82em;
    color: var(--fg);
  }

  .actions button:disabled {
    opacity: 0.4;
  }

  .width {
    display: inline-flex;
    align-items: center;
    width: 2.6rem;
  }

  .line {
    display: block;
    width: 100%;
    background: var(--fg);
    border-radius: 999px;
  }

  .full {
    margin: 0;
    font-size: 0.8em;
    color: var(--dim);
  }
</style>
