<script>
  // The big screen's look, for admins: every song has its own (a hash of the
  // song, see visuals/looks.js), and an admin can pick another for the song
  // playing now. The pick ends with the song; the next one gets its own again.
  // Each row shows a still of the look in the playing song's cover colours;
  // the names are the looks' code names, the same ones ?look= takes.
  import { SvelteMap } from 'svelte/reactivity';
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';
  import { chooseLook, LOOK_NAMES, looksFor, songLook } from './visuals/looks.js';
  import { previewFor } from './visuals/previews.js';
  import { moodOf } from './mood.js';

  let { onclose } = $props();

  const track = $derived(room.nowPlaying);
  const cover = $derived(track?.artPath ?? '');
  // The room's mood picks the looks a song chooses from: those first, the
  // rest after, all of them pickable.
  const mood = $derived(moodOf(room.settings?.mood));
  const moodLooks = $derived(looksFor(mood.code));
  const otherLooks = $derived(LOOK_NAMES.filter((name) => !moodLooks.includes(name)));
  const own = $derived(songLook(track, mood.code));
  // What the screen shows now, by the same rule the screen uses.
  const showing = $derived(chooseLook({ override: room.look, track, mood: mood.code }));
  const picked = $derived(showing !== own);

  /** Look name -> preview data URL, filled in as they are drawn. */
  const previews = new SvelteMap();

  // Redrawn in the new song's colours when the song changes.
  $effect(() => {
    const forCover = cover;
    const energy = mood.energy;
    let stale = false;
    previews.clear();

    for (const name of [...moodLooks, ...otherLooks]) {
      previewFor(name, forCover, energy).then((url) => {
        if (!stale && url) previews.set(name, url);
      });
    }

    return () => {
      stale = true;
    };
  });
</script>

<!-- Layout (sidebar on wide screens, drawer on narrow) is owned by App.svelte;
     this component is only the contents. -->
<div class="grip" aria-hidden="true"></div>

<header>
  <h2>{t('visuals.title')}</h2>
  <button type="button" class="close" aria-label={t('visuals.close')} onclick={onclose}>✕</button>
</header>

<div class="body">
  {#if !track?.trackId}
    <p class="hint">{t('visuals.nothingPlaying')}</p>
  {:else}
    <ol>
      {@render row('', own, t('visuals.automatic'), own, !picked)}
      {#each moodLooks as name (name)}
        {@render row(name, name, name, '', picked && showing === name)}
      {/each}
    </ol>
    {#if otherLooks.length}
      <p class="hint others">{t('visuals.otherMoods')}</p>
      <ol>
        {#each otherLooks as name (name)}
          {@render row(name, name, name, '', picked && showing === name)}
        {/each}
      </ol>
    {/if}
  {/if}
</div>

{#snippet row(value, look, label, detail, active)}
  <li>
    <button type="button" class:active aria-pressed={active} onclick={() => room.setLook(value)}>
      {#if previews.get(look)}
        <img class="preview" src={previews.get(look)} alt="" />
      {:else}
        <span class="preview placeholder" aria-hidden="true"></span>
      {/if}
      <span class="about">
        <span class="name">{label}</span>
        {#if detail}<span class="detail">{detail}</span>{/if}
      </span>
      {#if active}<span class="mark" aria-hidden="true">✓</span>{/if}
    </button>
  </li>
{/snippet}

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
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0.75rem 1rem 0.5rem;
    flex: none;
  }

  h2 {
    margin: 0;
    font-size: 1rem;
  }

  .close {
    background: transparent;
    border: 0;
    color: var(--dim);
    font-size: 1rem;
    padding: 0.25rem 0.4rem;
  }

  .body {
    padding: 0 1rem 0.75rem;
    overflow-y: auto;
    flex: 1;
    min-height: 0;
  }

  .hint {
    margin: 0;
    color: var(--dim);
    font-size: 0.9rem;
  }

  .others {
    margin: 1rem 0 0.5rem;
  }

  /* Rows like the queue's: picture, name, and what applies. */
  ol {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
  }

  li button {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 0.6rem;
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 0.5rem;
    padding: 0.4rem;
    color: inherit;
    font: inherit;
    text-align: left;
  }

  li button.active {
    border-color: var(--accent);
  }

  /* The automatic row stands apart from the looks below it. */
  li:first-child {
    margin-bottom: 0.4rem;
  }

  .preview {
    width: 4rem;
    height: 2.5rem;
    border-radius: 0.3rem;
    object-fit: cover;
    flex: none;
    background: var(--panel);
  }

  .about {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  .name {
    overflow-wrap: anywhere;
  }

  li button.active .name {
    color: var(--accent);
    font-weight: 600;
  }

  .detail {
    color: var(--dim);
    font-size: 0.8rem;
  }

  .mark {
    flex: none;
    color: var(--accent);
    padding: 0 0.3rem;
  }

  @media (max-width: 48rem) {
    .grip {
      display: block;
    }
  }
</style>
