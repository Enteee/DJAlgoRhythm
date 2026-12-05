<script>
  import { room } from './room.svelte.js';

  const track = $derived(room.nowPlaying);
</script>

{#if track}
  <div class="now" title={`${track.title} — ${track.artist}`}>
    <span class="note" aria-hidden="true">♪</span>
    <span class="text">
      <span class="title">{track.title}</span>
      <span class="sep">—</span>
      <span class="artist">{track.artist}</span>
      {#if track.requestedBy}
        <span class="by">· {track.requestedBy}</span>
      {/if}
    </span>
  </div>
{/if}

<style>
  .now {
    display: flex;
    align-items: baseline;
    gap: 0.35rem;
    min-width: 0;
    font-size: 0.85em;
    color: var(--dim);
  }

  .note {
    color: var(--accent);
  }

  /* One line that truncates: a long title must not push the header controls
     off a phone screen. */
  .text {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .title {
    color: var(--fg);
    font-weight: 600;
  }

  .by {
    font-style: italic;
  }
</style>
