<script>
  // The room's mood and what it keeps out, for admins: the mood (which steers
  // the AI DJ and the big screen), the styles the AI DJ avoids, the artists
  // it never plays, and "clear all". "Not this kind of music", which fills
  // both lists, is in the queue panel, on the playing song and every queued
  // one. The mood lasts until a restart, like the settings; the
  // lists are kept until cleared. The panel always shows what the server
  // last said, so two admins never see different lists.
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';
  import { MOODS, moodKey, moodOf } from './mood.js';
  import { artistKey, canAddStyle, cleanStyle, MAX_STYLE_CHARS } from './exclusions.js';

  let { onclose } = $props();

  const settings = $derived(room.settings);
  const mood = $derived(moodOf(settings?.mood).code);
  const styles = $derived(room.exclusions?.styles ?? []);
  const artists = $derived(room.exclusions?.artists ?? []);

  /** Sends the settings with the mood changed; the rest as the server said. */
  function setMood(code) {
    if (!settings) return;
    room.setSettings({ ...settings, mood: code });
  }

  let draft = $state('');
  const addable = $derived(canAddStyle(styles, draft));

  /** Puts the typed style on the list. */
  function addStyle(event) {
    event.preventDefault();
    if (!addable) return;
    room.avoidStyle(cleanStyle(draft));
    draft = '';
  }

  /** How long the armed clear button waits for its second tap. */
  const CONFIRM_MS = 4000;
  let armed = $state(false);
  let armedTimer;

  /** Empties both lists on the second tap; the first only arms the button. */
  function clearAll() {
    clearTimeout(armedTimer);
    if (!armed) {
      armed = true;
      armedTimer = setTimeout(() => (armed = false), CONFIRM_MS);
      return;
    }
    armed = false;
    room.clearExclusions();
  }
</script>

<!-- Layout (sidebar on wide screens, drawer on narrow) is owned by App.svelte;
     this component is only the contents. -->
<div class="grip" aria-hidden="true"></div>

<header>
  <h2>{t('moodPanel.title')}</h2>
  <button type="button" class="close" aria-label={t('moodPanel.close')} onclick={onclose}>✕</button>
</header>

<div class="body">
  {#if !settings}
    <p class="hint">{t('moodPanel.loading')}</p>
  {:else}
    <ul>
      <li class="row column">
        <span class="text">
          <strong id="mood-label">{t('moodPanel.mood')}</strong>
          <span class="hint">{t('moodPanel.moodHint')}</span>
        </span>
        <span class="pills" role="radiogroup" aria-labelledby="mood-label">
          {#each MOODS as each (each.code)}
            <button
              type="button"
              role="radio"
              aria-checked={mood === each.code}
              class:active={mood === each.code}
              onclick={() => setMood(each.code)}
            >
              <span class="emoji" aria-hidden="true">{each.emoji}</span>
              {t(moodKey(each.code))}
            </button>
          {/each}
        </span>
      </li>

      <li>
        <label class="row switch">
          <span class="text">
            <strong>{t('moodPanel.quiz')}</strong>
            <span class="hint">{t('moodPanel.quizHint')}</span>
          </span>
          <input
            type="checkbox"
            role="switch"
            checked={settings.songQuiz === true}
            onchange={(event) => room.setSettings({ ...settings, songQuiz: event.currentTarget.checked })}
          />
        </label>
      </li>

      <li class="row column">
        <span class="text">
          <strong id="avoid-label">{t('moodPanel.avoid')}</strong>
          <span class="hint">{t('moodPanel.avoidHint')}</span>
        </span>
        {#if styles.length}
          <ul class="chips" aria-labelledby="avoid-label">
            {#each styles as style (style)}
              <li class="chip">
                <span>{style}</span>
                <button
                  type="button"
                  aria-label={t('moodPanel.forget', { style })}
                  onclick={() => room.forgetStyle(style)}>✕</button
                >
              </li>
            {/each}
          </ul>
        {:else}
          <p class="hint">{t('moodPanel.noStyles')}</p>
        {/if}
        <form class="add" onsubmit={addStyle}>
          <input
            type="text"
            bind:value={draft}
            maxlength={MAX_STYLE_CHARS}
            placeholder={t('moodPanel.avoidPlaceholder')}
            aria-labelledby="avoid-label"
            enterkeyhint="done"
          />
          <button type="submit" disabled={!addable}>{t('moodPanel.add')}</button>
        </form>
      </li>

      <li class="row column">
        <span class="text">
          <strong id="artists-label">{t('moodPanel.artists')}</strong>
          <span class="hint">{t('moodPanel.artistsHint')}</span>
        </span>
        {#if artists.length}
          <ul class="chips" aria-labelledby="artists-label">
            {#each artists as artist (artistKey(artist))}
              <li class="chip">
                <span>{artist.name}</span>
                <button
                  type="button"
                  aria-label={t('moodPanel.unblock', { name: artist.name })}
                  onclick={() => room.unblockArtist(artistKey(artist))}>✕</button
                >
              </li>
            {/each}
          </ul>
        {:else}
          <p class="hint">{t('moodPanel.noArtists')}</p>
        {/if}
      </li>
    </ul>

    <section class="danger" aria-labelledby="clear-label">
      <span class="text">
        <strong id="clear-label">{t('moodPanel.clear')}</strong>
        <span class="hint">{t('moodPanel.clearHint')}</span>
      </span>
      <button
        type="button"
        class:armed
        disabled={!styles.length && !artists.length}
        onclick={clearAll}
      >
        {armed ? t('moodPanel.clearConfirm') : t('moodPanel.clear')}
      </button>
    </section>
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

  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .row {
    display: flex;
    gap: 0.6rem;
    padding: 0.6rem 0.75rem;
    border-radius: var(--radius);
    background: var(--panel-raised);
  }

  /* The song quiz's switch, like the Settings panel's. */
  .switch {
    align-items: center;
    justify-content: space-between;
    cursor: pointer;
  }

  .switch input {
    flex: none;
    width: 1.25rem;
    height: 1.25rem;
    accent-color: var(--accent);
  }

  .column {
    flex-direction: column;
    align-items: stretch;
  }

  .text {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    min-width: 0;
  }

  .hint {
    margin: 0;
    color: var(--dim);
    font-size: 0.85rem;
  }

  .song {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .pills {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }

  .pills button {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.35rem 0.7rem;
    border-radius: 999px;
    border: 1px solid var(--line);
    background: var(--panel);
    color: inherit;
  }

  .pills button.active {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-ink);
    font-weight: 600;
  }

  .chips {
    flex-direction: row;
    flex-wrap: wrap;
    gap: 0.4rem;
  }

  .chip {
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    max-width: 100%;
    padding: 0.2rem 0.2rem 0.2rem 0.7rem;
    border-radius: 999px;
    border: 1px solid var(--line);
    background: var(--panel);
  }

  .chip span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .chip button {
    flex: none;
    border: 0;
    background: transparent;
    color: var(--dim);
    padding: 0.15rem 0.45rem;
    border-radius: 999px;
  }

  .add {
    display: flex;
    gap: 0.4rem;
  }

  .add input {
    flex: 1;
    min-width: 0;
    padding: 0.5rem 0.7rem;
    border-radius: var(--radius);
    border: 1px solid var(--line);
    background: var(--panel);
    color: inherit;
    font: inherit;
  }

  .add button {
    flex: none;
    padding: 0.5rem 0.9rem;
    border-radius: var(--radius);
    border: 1px solid var(--accent);
    background: var(--accent);
    color: var(--accent-ink);
    font-weight: 600;
  }

  .add button:disabled {
    opacity: 0.4;
  }

  /* Set apart: clearing cannot be undone. */
  .danger {
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
    margin-top: 1.25rem;
    padding: 0.75rem;
    border-radius: var(--radius);
    border: 1px solid var(--danger);
    background: var(--danger-bg);
  }

  .danger button {
    padding: 0.6rem 1rem;
    border-radius: var(--radius);
    border: 1px solid var(--danger);
    background: transparent;
    color: var(--danger);
    font-weight: 600;
  }

  .danger button.armed {
    background: var(--danger);
    color: var(--danger-ink);
  }

  .danger button:disabled {
    opacity: 0.4;
  }

  @media (max-width: 48rem) {
    .grip {
      display: block;
    }
  }
</style>
