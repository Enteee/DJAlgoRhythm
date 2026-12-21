<script>
  // The big screen's moving background: the cover's colours, moving with the
  // music. Several looks (see renderers.js) chosen by the caller; this component
  // owns the canvas, the animation loop and the colour cross-fade.
  import { SPECTRUM_BANDS, blobRenderer } from './renderers.js';
  import { LOOKS } from './looks.js';
  import { FALLBACK_PALETTE, loadCover } from './palette.js';
  import { drive, easeEnergy, swayed } from './energy.js';
  import { walled } from './looks/wall.js';
  import { onFrame } from '../frame.js';

  /**
   * @type {{
   *   cover: string,
   *   look: keyof typeof LOOKS,
   *   playing: boolean,
   *   audio: import('./audio.js').AudioLevels,
   *   energy?: number,
   * }}
   */
  let { cover, look, playing, audio, energy = 0.7 } = $props();

  // Read by the frame loop, not reactively: a mood change eases in over a
  // few seconds (easeEnergy) instead of restarting the look.
  let targetEnergy = 0.7;
  $effect(() => {
    targetEnergy = energy;
  });
  let currentEnergy = 0.7;

  /** Fraction of the way to the new palette per frame: about 2 s at 60 fps. */
  const FADE_RATE = 0.025;
  /** How fast a beat's flash dies away, per frame. */
  const PULSE_DECAY = 0.88;
  /** The most pixels a look renders at scale 1: a full HD screen's. */
  const MAX_PIXELS = 1920 * 1080;

  const reducedMotion =
    typeof window !== 'undefined' &&
    window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;

  /** @type {HTMLCanvasElement | undefined} */
  let canvas = $state();

  // Where the colours are heading, and where they are now (floats, so the
  // fade is smooth rather than stepping through integers).
  let target = FALLBACK_PALETTE;
  let current = FALLBACK_PALETTE.map((colour) => [...colour]);
  // The artwork itself, for the looks that draw it; null without one.
  /** @type {HTMLImageElement | null} */
  let coverImage = null;

  $effect(() => {
    let stale = false;

    loadCover(cover).then(({ palette, image }) => {
      if (stale) return;
      target = palette;
      coverImage = image;
    });

    return () => {
      stale = true;
    };
  });

  // One renderer per look; {#key look} below gives each a fresh canvas, since
  // a canvas that once handed out a 2D context can never give WebGL.
  $effect(() => {
    // ?look=off: no background at all, for measuring the rest of the screen.
    if (!canvas || look === 'off') return;

    const renderer = LOOKS[look]?.(canvas) || walled(blobRenderer)(canvas);
    if (!renderer) return;

    // At most a full HD screen's pixels times the look's own scale: a 4K
    // wall costs what a 1080p one does, and the looks are soft enough that
    // nobody sees the difference.
    const resize = () => {
      const density = window.devicePixelRatio || 1;
      const pixels = window.innerWidth * window.innerHeight * density * density;
      const cap = Math.min(1, Math.sqrt(MAX_PIXELS / Math.max(1, pixels)));
      const ratio = density * cap * renderer.scale;
      canvas.width = Math.max(1, Math.round(window.innerWidth * ratio));
      canvas.height = Math.max(1, Math.round(window.innerHeight * ratio));
    };
    resize();
    window.addEventListener('resize', resize);

    let last = performance.now();
    let time = Math.random() * 100;
    let pulse = 0;
    let lastGlow = -1;

    function draw(now) {
      const dt = Math.min(0.1, (now - last) / 1000);
      last = now;

      currentEnergy = easeEnergy(currentEnergy, targetEnergy, dt);
      const { pace, punch, glow } = drive(currentEnergy);
      const levels = swayed(audio.levels(now, playing), currentEnergy);
      // The mood's pace runs every look's own clock too.
      const paced = dt * pace;

      // The mids set the pace: busy music flows faster.
      time += paced * (0.12 + 0.35 * levels.mid);
      pulse = levels.beat ? punch : pulse * PULSE_DECAY;
      // Only written when it moves visibly: a style per frame costs a style recalc.
      if (Math.abs(glow - lastGlow) > 0.01) {
        lastGlow = glow;
        canvas.style.opacity = glow.toFixed(2);
      }

      for (let i = 0; i < current.length; i++) {
        for (let c = 0; c < 3; c++) {
          current[i][c] += (target[i][c] - current[i][c]) * FADE_RATE;
        }
      }

      const spectrum = audio.spectrum(SPECTRUM_BANDS, now, playing);
      // Only a look that asks for the sound itself gets it.
      const waveform = renderer.waveform ? audio.waveform(renderer.waveform, now, playing) : null;
      renderer.draw({
        palette: current,
        time,
        dt: paced,
        ...levels,
        pulse,
        spectrum,
        waveform,
        cover: coverImage,
        energy: currentEnergy,
      });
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

    const stop = onFrame(draw);

    return () => {
      stop();
      window.removeEventListener('resize', resize);
      renderer.destroy();
    };
  });
</script>

{#key look}
  <canvas bind:this={canvas} aria-hidden="true" data-background></canvas>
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
