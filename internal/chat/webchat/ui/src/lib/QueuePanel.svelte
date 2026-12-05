<script>
  import { room } from './room.svelte.js';

  let { onclose } = $props();

  const entries = $derived(room.queue);
  const committedCount = $derived(entries.filter((entry) => entry.committed).length);

  /** Renders a wait as a short, honest estimate rather than a precise clock. */
  function waitLabel(ms) {
    if (!ms || ms < 0) return 'next';

    const minutes = Math.round(ms / 60000);
    if (minutes < 1) return 'soon';
    return `in ${minutes} min`;
  }

  function vote(entry, direction) {
    room.voteQueue(entry.id, direction);
  }
</script>

<!-- Layout (sidebar on wide screens, drawer on narrow) is owned by App.svelte;
     this component is only the contents. -->
<div class="grip" aria-hidden="true"></div>

<header>
  <h2>Up next</h2>
  {#if room.isAdmin}
    <!-- Admin-only, because it changes what the whole room hears. -->
    <button type="button" class="skip" onclick={() => room.skipTrack()}>Skip current</button>
  {/if}
  <button type="button" class="close" aria-label="Close the queue" onclick={onclose}>✕</button>
</header>

<div class="body">
  {#if entries.length === 0}
    <p class="hint">Nothing queued yet. Name a song in the chat and it turns up here.</p>
  {/if}

  <ol>
    {#each entries as entry, index (entry.id || `committed-${index}`)}
      <li class:locked={entry.committed}>
        {#if entry.artPath}
          <img class="cover" src={entry.artPath} alt="" />
        {:else}
          <span class="cover placeholder" aria-hidden="true">♪</span>
        {/if}

        <span class="about">
          <span class="title">{entry.title}</span>
          <span class="artist">{entry.artist}</span>
          <span class="meta">
            {waitLabel(entry.playsInMs)}
            {#if entry.requestedBy}
              · {entry.requestedBy}
            {:else if !entry.committed}
              · picked by the bot
            {/if}
          </span>
        </span>

        {#if entry.committed}
          <!-- No controls on purpose: Spotify's queue is append-only, so once a
               track is handed over it can only be skipped. Saying so stops the
               missing buttons reading as a bug. -->
          <span class="lock" title="Already queued with Spotify, so it can no longer be moved">
            locked
          </span>
        {:else}
          <span class="votes">
            <button
              type="button"
              class:on={room.myVote(entry) === 1}
              aria-label={`Vote ${entry.title} up`}
              aria-pressed={room.myVote(entry) === 1}
              onclick={() => vote(entry, 1)}
            >
              ▲
            </button>
            <span class="score" class:up={entry.score > 0} class:down={entry.score < 0}>
              {entry.score ?? 0}
            </span>
            <button
              type="button"
              class:on={room.myVote(entry) === -1}
              aria-label={`Vote ${entry.title} down`}
              aria-pressed={room.myVote(entry) === -1}
              onclick={() => vote(entry, -1)}
            >
              ▼
            </button>
            {#if room.isAdmin}
              <button
                type="button"
                class="drop"
                aria-label={`Remove ${entry.title} from the queue`}
                onclick={() => room.removeQueue(entry.id)}
              >
                ✕
              </button>
            {/if}
          </span>
        {/if}
      </li>
    {/each}
  </ol>

  {#if committedCount > 0 && entries.length > committedCount}
    <p class="hint">
      The first {committedCount === 1 ? 'track is' : `${committedCount} tracks are`} already with
      Spotify and cannot be reordered. Voting decides the order of everything below.
    </p>
  {/if}
</div>

<style>
  /* Drawer handle; only visible in the narrow-screen layout. */
  .grip {
    display: none;
    width: 2.5rem;
    height: 0.25rem;
    border-radius: 999px;
    background: var(--line);
    margin: 0.5rem auto 0;
    flex: none;
  }

  header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.75rem 1rem 0.5rem;
    flex: none;
  }

  h2 {
    margin: 0;
    font-size: 1rem;
    flex: 1;
  }

  .skip {
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 0.2rem 0.6rem;
    font-size: 0.78em;
    color: var(--dim);
  }

  .skip:hover {
    border-color: var(--accent);
    color: var(--fg);
  }

  .close {
    background: transparent;
    border: 0;
    color: var(--dim);
    font-size: 1rem;
    padding: 0.25rem 0.4rem;
  }

  .body {
    padding: 0 0.75rem 1rem;
    overflow-y: auto;
  }

  ol {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
  }

  li {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 0.5rem;
    padding: 0.4rem;
  }

  /* Committed entries read as settled rather than interactive. */
  li.locked {
    background: transparent;
    border-style: dashed;
  }

  .cover {
    width: 2.5rem;
    height: 2.5rem;
    border-radius: 0.3rem;
    object-fit: cover;
    flex: none;
    background: var(--panel);
  }

  .cover.placeholder {
    display: grid;
    place-items: center;
    color: var(--dim);
  }

  .about {
    display: flex;
    flex-direction: column;
    min-width: 0;
    flex: 1;
    line-height: 1.25;
  }

  /* Each line truncates: a long title must not widen the panel or push the
     vote controls out of reach. */
  .title,
  .artist,
  .meta {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .title {
    font-weight: 600;
    font-size: 0.9em;
  }

  .artist {
    font-size: 0.8em;
    color: var(--dim);
  }

  .meta {
    font-size: 0.72em;
    color: var(--dim);
  }

  .votes {
    display: flex;
    align-items: center;
    gap: 0.15rem;
    flex: none;
  }

  .votes button {
    background: transparent;
    border: 1px solid transparent;
    border-radius: 0.3rem;
    color: var(--dim);
    font-size: 0.7em;
    padding: 0.2rem 0.3rem;
    line-height: 1;
  }

  .votes button:hover {
    color: var(--fg);
    border-color: var(--line);
  }

  .votes button.on {
    color: var(--accent);
    border-color: var(--accent);
  }

  .votes .drop:hover {
    color: #f0a8a8;
  }

  .score {
    font-size: 0.78em;
    font-variant-numeric: tabular-nums;
    min-width: 1.2rem;
    text-align: center;
    color: var(--dim);
  }

  .score.up {
    color: var(--accent);
  }

  .score.down {
    color: #f0a8a8;
  }

  .lock {
    font-size: 0.7em;
    color: var(--dim);
    flex: none;
    padding-right: 0.2rem;
  }

  .hint {
    font-size: 0.78em;
    color: var(--dim);
    margin: 0.6rem 0.25rem 0;
  }

  @media (max-width: 48rem) {
    .grip {
      display: block;
    }
  }
</style>
