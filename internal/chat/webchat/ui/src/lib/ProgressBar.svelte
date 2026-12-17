<script>
  // How far into the song the room is, under the cover on the big screen.
  // The server sends a position on news (a new track, a seek, a pause) and
  // every few seconds; in between it is counted on here, once per frame.
  import { room } from './room.svelte.js';
  import { positionAt } from './lyrics.js';

  // compact is the chat header's variant: a hairline, no times.
  /** @type {{ track: { trackId?: string, durationMs?: number }, compact?: boolean }} */
  let { track, compact = false } = $props();

  let now = $state(performance.now());

  // Only a position for this very track: right after a change the last one
  // may still be the old track's.
  const playback = $derived(
    track?.trackId && room.playback?.trackId === track.trackId ? room.playback : null,
  );
  const duration = $derived(track?.durationMs ?? 0);
  const elapsed = $derived(
    playback && duration ? Math.min(Math.max(positionAt(playback, now), 0), duration) : null,
  );

  $effect(() => {
    if (!playback?.playing) {
      now = performance.now();
      return;
    }

    let frame = requestAnimationFrame(function tick(at) {
      now = at;
      frame = requestAnimationFrame(tick);
    });

    return () => cancelAnimationFrame(frame);
  });

  /** @param {number} ms */
  function clock(ms) {
    const seconds = Math.floor(ms / 1000);
    return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;
  }
</script>

{#if elapsed !== null}
  <div class="progress" class:paused={!playback.playing} class:compact>
    <div
      class="bar"
      role="progressbar"
      aria-valuemin="0"
      aria-valuemax={Math.round(duration / 1000)}
      aria-valuenow={Math.round(elapsed / 1000)}
    >
      <div class="fill" style:transform={`scaleX(${elapsed / duration})`}></div>
    </div>
    {#if !compact}
      <div class="times">
        <span>{clock(elapsed)}</span>
        <span>{clock(duration)}</span>
      </div>
    {/if}
  </div>
{/if}

<style>
  .progress {
    width: min(100%, 42vh);
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    margin-top: 0.6rem;
  }

  .bar {
    height: 0.35rem;
    border-radius: 999px;
    background: rgb(255 255 255 / 18%);
    overflow: hidden;
  }

  .fill {
    height: 100%;
    background: var(--accent);
    transform-origin: left;
    border-radius: inherit;
  }

  .compact {
    width: 100%;
    margin-top: 0.25rem;
  }

  .compact .bar {
    height: 2px;
  }

  .paused .fill {
    opacity: 0.5;
  }

  .times {
    display: flex;
    justify-content: space-between;
    font-size: 0.85rem;
    color: var(--dim);
    font-variant-numeric: tabular-nums;
  }
</style>
