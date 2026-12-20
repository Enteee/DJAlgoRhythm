<script>
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';

  // readonly is the big screen's copy: the same list, with scores but without
  // the buttons, the skip control or a close button. social false (the big
  // screen with the social playlist off) leaves out who asked and the scores:
  // just the music. A guest who may not take part sees the scores without
  // the vote buttons.
  let { onclose, readonly = false, social = true } = $props();

  const entries = $derived(room.queue);
  const committedCount = $derived(entries.filter((entry) => entry.committed).length);

  /** Renders a wait as a short, honest estimate rather than a precise clock. */
  function waitLabel(ms) {
    if (!ms || ms < 0) return t('queue.waitNext');

    const minutes = Math.round(ms / 60000);
    if (minutes < 1) return t('queue.waitSoon');

    return t('queue.waitMinutes', { count: minutes });
  }

  function vote(entry, direction) {
    room.voteQueue(entry.id, direction);
  }
</script>

<!-- Layout (sidebar on wide screens, drawer on narrow) is owned by App.svelte;
     this component is only the contents. -->
{#if !readonly}<div class="grip" aria-hidden="true"></div>{/if}

<header>
  <h2>
    {t('queue.title')}
    {#if readonly && entries.length > 0}
      <!-- The big screen shows only the rows that fit and never scrolls, so
           the size of the queue is said here instead. -->
      <span class="count">{t('queue.count', { count: entries.length })}</span>
    {/if}
  </h2>
  {#if readonly}
    <!-- Nothing to control or close on the big screen. -->
  {:else if room.isAdmin}
    <!-- Admin-only, because it changes what the whole room hears. -->
    <button type="button" class="skip" onclick={() => room.skipTrack()}>{t('queue.skip')}</button>
  {/if}
  {#if !readonly}
    <button type="button" class="close" aria-label={t('queue.close')} onclick={onclose}>✕</button>
  {/if}
</header>

<div class="body" class:readonly>
  {#if entries.length === 0}
    <p class="hint">{t('queue.empty')}</p>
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
            {#if entry.requestedBy && social}
              · {entry.requestedBy}
            {:else if !entry.committed && social}
              · {t('queue.byBot')}
            {/if}
          </span>
        </span>

        {#if entry.committed}
          <!-- No controls on purpose: Spotify's queue is append-only, so once a
               track is handed over it can only be skipped. Saying so stops the
               missing buttons reading as a bug. -->
          <span class="lock" title={t('queue.lockedTitle')}>
            {t('queue.locked')}
          </span>
        {:else if readonly || !room.canInteract}
          {#if social}
            <span class="votes">
              <span class="score" class:up={entry.score > 0} class:down={entry.score < 0}>
                {entry.score ?? 0}
              </span>
            </span>
          {/if}
        {:else}
          <span class="votes">
            <button
              type="button"
              class:on={room.myVote(entry) === 1}
              aria-label={t('queue.voteUp', { title: entry.title })}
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
              aria-label={t('queue.voteDown', { title: entry.title })}
              aria-pressed={room.myVote(entry) === -1}
              onclick={() => vote(entry, -1)}
            >
              ▼
            </button>
            {#if room.isAdmin}
              <!-- Hands the track to Spotify immediately, which also locks it:
                   the row moves into the committed zone above. Admin-only
                   because it overrides whatever the room voted for. -->
              <button
                type="button"
                class="jump"
                title={t('queue.playNext', { title: entry.title })}
                aria-label={t('queue.playNext', { title: entry.title })}
                onclick={() => room.playNext(entry.id)}
              >
                ⏭
              </button>
              <button
                type="button"
                class="drop"
                aria-label={t('queue.remove', { title: entry.title })}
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

  {#if !readonly && committedCount > 0 && entries.length > committedCount}
    <!-- One whole sentence from the catalog: German and French move the verb,
         so a spliced "track is" / "tracks are" cannot be translated. Not on
         the big screen, where its two lines cost a row of the queue and the
         "locked" label says the same. -->
    <p class="hint">{t('queue.committedNote', { count: committedCount })}</p>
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
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 0.5rem;
  }

  .count {
    font-size: 0.75em;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    color: var(--accent);
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 0.05rem 0.55rem;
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

  /* The big screen: nobody can scroll a wall. The list fills what the panel
     has, and a row that does not fit whole wraps into a second column that
     the hidden overflow keeps off screen, so no row is ever cut in half. */
  .body.readonly {
    flex: 1;
    min-height: 0;
    /* On a 720p beamer the panel has room for about one row; the phone
       drawer's bottom padding would cut into it. */
    padding-bottom: 0.5rem;
    overflow: hidden;
    display: flex;
    flex-direction: column;
  }

  .body.readonly ol {
    flex: 1;
    min-height: 0;
    flex-wrap: wrap;
    align-content: flex-start;
    column-gap: 2rem;
  }

  .body.readonly li {
    width: 100%;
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

  /* Title and artist are track data and stay on one line: a long title must
     not widen the panel or push the vote controls out of reach. */
  .title,
  .artist {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* The meta line is translated prose and runs 20-35% longer in German and
     French, so it clamps to two lines rather than vanishing behind an
     ellipsis. Same pattern as .quote in Message.svelte. */
  .meta {
    display: -webkit-box;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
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

  /* Green rather than the destructive red of .drop: this one adds music. */
  .votes .jump:hover {
    color: #a8f0b8;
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
