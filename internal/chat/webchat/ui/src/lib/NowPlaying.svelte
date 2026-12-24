<script>
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';
  import { clock, guessing, revealed, secondsUntil } from './quiz.js';
  import ProgressBar from './ProgressBar.svelte';

  const track = $derived(room.nowPlaying);
  // During the song quiz the server sends no title or artist while a round
  // is guessed; the bar says so, with the time left.
  const hidden = $derived(guessing(room.quiz));
  const winner = $derived(revealed(room.quiz) ? room.quiz.winnerName : '');

  /** Ticks once a second while a round is guessed, for the countdown. */
  let now = $state(Date.now());
  $effect(() => {
    if (!hidden) return;
    now = Date.now();
    const timer = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(timer);
  });
  const left = $derived(hidden ? clock(secondsUntil(room.quiz.guessEndsAtMs, now)) : '');
</script>

{#if track && hidden}
  <div class="wrap">
  <div class="now quiz">
    <span class="note" aria-hidden="true">🎲</span>
    <span class="text">
      <span class="title">{t('quiz.guess')}</span>
      <span class="by">· {left}</span>
    </span>
  </div>
  <ProgressBar {track} compact />
  </div>
{:else if track}
  <div class="wrap">
  <div class="now" title={`${track.title} — ${track.artist}`}>
    <span class="note" aria-hidden="true">♪</span>
    <span class="text">
      <span class="title">{track.title}</span>
      <span class="sep">—</span>
      <span class="artist">{track.artist}</span>
      {#if winner}
        <span class="by">· {t('quiz.gotIt', { name: winner })}</span>
      {:else if track.requestedBy}
        <span class="by">· {track.requestedBy}</span>
      {/if}
    </span>
  </div>
  <ProgressBar {track} compact />
  </div>
{/if}

<style>
  .wrap {
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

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
