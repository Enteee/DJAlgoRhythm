<script>
  // The big screen's moving background: the cover's colours, moving with the
  // music. Several looks (see renderers.js) chosen by the caller; this component
  // owns the canvas, the animation loop and the colour cross-fade.
  import {
    SPECTRUM_BANDS,
    blobRenderer,
    particleRenderer,
    ridgeRenderer,
    shaderRenderer,
    spectrumRenderer,
    waterfallRenderer,
  } from './renderers.js';
  import { FALLBACK_PALETTE, loadPalette } from './palette.js';

  /**
   * @type {{
   *   cover: string,
   *   look: 'blobs' | 'shader' | 'spectrum' | 'particles' | 'waterfall' | 'ridges',
   *   playing: boolean,
   *   audio: import('./audio.js').AudioLevels,
   * }}
   */
  let { cover, look, playing, audio } = $props();

  /** Fraction of the way to the new palette per frame: about 2 s at 60 fps. */
  const FADE_RATE = 0.025;
  /** How fast a beat's flash dies away, per frame. */
  const PULSE_DECAY = 0.88;

  const reducedMotion =
    typeof window !== 'undefined' &&
    window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;

  /** @type {HTMLCanvasElement | undefined} */
  let canvas = $state();

  // Where the colours are heading, and where they are now (floats, so the
  // fade is smooth rather than stepping through integers).
  let target = FALLBACK_PALETTE;
  let current = FALLBACK_PALETTE.map((colour) => [...colour]);

  $effect(() => {
    let stale = false;

    loadPalette(cover).then((palette) => {
      if (!stale) target = palette;
    });

    return () => {
      stale = true;
    };
  });

  // One renderer per look; {#key look} below gives each a fresh canvas, since
  // a canvas that once handed out a 2D context can never give WebGL.
  $effect(() => {
    if (!canvas) return;

    const pick = {
      shader: shaderRenderer,
      spectrum: spectrumRenderer,
      particles: particleRenderer,
      waterfall: waterfallRenderer,
      ridges: ridgeRenderer,
    }[look];
    const renderer = pick?.(canvas) || blobRenderer(canvas);
    if (!renderer) return;

    const resize = () => {
      const ratio = (window.devicePixelRatio || 1) * renderer.scale;
      canvas.width = Math.max(1, Math.round(window.innerWidth * ratio));
      canvas.height = Math.max(1, Math.round(window.innerHeight * ratio));
    };
    resize();
    window.addEventListener('resize', resize);

    let frame = 0;
    let last = performance.now();
    let time = Math.random() * 100;
    let pulse = 0;

    function draw(now) {
      const dt = Math.min(0.1, (now - last) / 1000);
      last = now;

      const levels = audio.levels(now, playing);

      // The mids set the pace: busy music flows faster.
      time += dt * (0.12 + 0.35 * levels.mid);
      pulse = levels.beat ? 1 : pulse * PULSE_DECAY;

      for (let i = 0; i < current.length; i++) {
        for (let c = 0; c < 3; c++) {
          current[i][c] += (target[i][c] - current[i][c]) * FADE_RATE;
        }
      }

      const spectrum = audio.spectrum(SPECTRUM_BANDS, now, playing);
      renderer.draw({ palette: current, time, dt, ...levels, pulse, spectrum });

      if (!reducedMotion) frame = requestAnimationFrame(draw);
    }

    if (reducedMotion) {
      // One still frame in the cover's colours, redrawn as they change.
      current = target.map((colour) => [...colour]);
      draw(performance.now());
      const redraw = setInterval(() => {
        current = target.map((colour) => [...colour]);
        draw(performance.now());
      }, 2000);

      return () => {
        clearInterval(redraw);
        window.removeEventListener('resize', resize);
        renderer.destroy();
      };
    }

    frame = requestAnimationFrame(draw);

    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener('resize', resize);
      renderer.destroy();
    };
  });
</script>

{#key look}
  <canvas bind:this={canvas} aria-hidden="true"></canvas>
{/key}

<style>
  canvas {
    position: fixed;
    inset: 0;
    width: 100vw;
    height: 100vh;
    z-index: 0;
    pointer-events: none;
    display: block;
  }
</style>
