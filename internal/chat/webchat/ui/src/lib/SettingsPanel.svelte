<script>
  // The settings an admin can change mid-party: admin approval, community
  // approval, the flood limit, the big screen's lyrics, private messages
  // and the languages the big screen rotates through. They start from
  // the box's startup settings and last until it restarts. The panel always
  // shows what the server last said, so two admins never see different
  // values; every change sends all of them at once.
  import { room } from './room.svelte.js';
  import { LANGUAGES, t } from './i18n.svelte.js';
  import { MOODS, moodKey, moodOf } from './mood.js';

  let { onclose } = $props();

  /** Bounds, the same the server enforces (core/settings.go). */
  const MAX_COMMUNITY = 20;
  const MIN_FLOOD = 1;
  const MAX_FLOOD = 60;

  const settings = $derived(room.settings);
  const mood = $derived(moodOf(settings?.mood).code);

  /** Sends the settings with one field changed. */
  function change(field, value) {
    if (!settings) return;
    room.setSettings({ ...settings, [field]: value });
  }

  /** Puts a language into the big screen's rotation, or takes it out. */
  function toggleLanguage(code, on) {
    const current = new Set(settings.screenLanguages ?? []);
    if (on) current.add(code);
    else current.delete(code);
    // In menu order; the server keeps that order too.
    change(
      'screenLanguages',
      LANGUAGES.map((language) => language.code).filter((c) => current.has(c)),
    );
  }

  /** How long the armed clear button waits for its second tap. */
  const CONFIRM_MS = 4000;
  let armed = $state(false);
  let armedTimer;

  /** Clears the playlist on the second tap; the first only arms the button. */
  function clearPlaylist() {
    if (room.clearing) return;
    if (!armed) {
      armed = true;
      clearTimeout(armedTimer);
      armedTimer = setTimeout(() => (armed = false), CONFIRM_MS);
      return;
    }
    armed = false;
    clearTimeout(armedTimer);
    room.clearPlaylist();
  }

  /** Steps a number by delta within its bounds. */
  function step(field, delta, min, max) {
    const next = Math.min(max, Math.max(min, settings[field] + delta));
    if (next !== settings[field]) change(field, next);
  }
</script>

<!-- Layout (sidebar on wide screens, drawer on narrow) is owned by App.svelte;
     this component is only the contents. -->
<div class="grip" aria-hidden="true"></div>

<header>
  <h2>{t('settings.title')}</h2>
  <button type="button" class="close" aria-label={t('settings.close')} onclick={onclose}>✕</button>
</header>

<div class="body">
  {#if !settings}
    <p class="hint">{t('settings.loading')}</p>
  {:else}
    <ul>
      <li class="row moods-row">
        <span class="text">
          <strong id="mood-label">{t('settings.mood')}</strong>
          <span class="hint">{t('settings.moodHint')}</span>
        </span>
        <span class="moods" role="radiogroup" aria-labelledby="mood-label">
          {#each MOODS as each (each.code)}
            <button
              type="button"
              role="radio"
              aria-checked={mood === each.code}
              class:active={mood === each.code}
              onclick={() => change('mood', each.code)}
            >
              <span class="emoji" aria-hidden="true">{each.emoji}</span>
              {t(moodKey(each.code))}
            </button>
          {/each}
        </span>
      </li>

      <li>
        <label class="row">
          <span class="text">
            <strong>{t('settings.adminApproval')}</strong>
            <span class="hint">{t('settings.adminApprovalHint')}</span>
          </span>
          <input
            type="checkbox"
            role="switch"
            checked={settings.adminApproval}
            onchange={(event) => change('adminApproval', event.currentTarget.checked)}
          />
        </label>
      </li>

      <li class="row">
        <span class="text">
          <strong id="community-label">{t('settings.communityApproval')}</strong>
          <span class="hint">{t('settings.communityApprovalHint')}</span>
        </span>
        <span class="stepper" role="group" aria-labelledby="community-label">
          <button
            type="button"
            aria-label={t('settings.less')}
            disabled={settings.communityApproval <= 0}
            onclick={() => step('communityApproval', -1, 0, MAX_COMMUNITY)}>−</button
          >
          <output>
            {settings.communityApproval > 0
              ? t('settings.thumbs', { count: settings.communityApproval })
              : t('settings.off')}
          </output>
          <button
            type="button"
            aria-label={t('settings.more')}
            disabled={settings.communityApproval >= MAX_COMMUNITY}
            onclick={() => step('communityApproval', 1, 0, MAX_COMMUNITY)}>+</button
          >
        </span>
      </li>

      <li class="row">
        <span class="text">
          <strong id="flood-label">{t('settings.floodLimit')}</strong>
          <span class="hint">{t('settings.floodLimitHint')}</span>
        </span>
        <span class="stepper" role="group" aria-labelledby="flood-label">
          <button
            type="button"
            aria-label={t('settings.less')}
            disabled={settings.floodLimit <= MIN_FLOOD}
            onclick={() => step('floodLimit', -1, MIN_FLOOD, MAX_FLOOD)}>−</button
          >
          <output>{t('settings.perMinute', { count: settings.floodLimit })}</output>
          <button
            type="button"
            aria-label={t('settings.more')}
            disabled={settings.floodLimit >= MAX_FLOOD}
            onclick={() => step('floodLimit', 1, MIN_FLOOD, MAX_FLOOD)}>+</button
          >
        </span>
      </li>

      <li>
        <label class="row">
          <span class="text">
            <strong>{t('settings.lyrics')}</strong>
            <span class="hint">{t('settings.lyricsHint')}</span>
          </span>
          <input
            type="checkbox"
            role="switch"
            checked={settings.lyrics}
            onchange={(event) => change('lyrics', event.currentTarget.checked)}
          />
        </label>
      </li>

      <li>
        <label class="row">
          <span class="text">
            <strong>{t('settings.social')}</strong>
            <span class="hint">{t('settings.socialHint')}</span>
          </span>
          <input
            type="checkbox"
            role="switch"
            checked={settings.socialPlaylist !== false}
            onchange={(event) => change('socialPlaylist', event.currentTarget.checked)}
          />
        </label>
      </li>

      <li>
        <label class="row">
          <span class="text">
            <strong>{t('settings.privateMessages')}</strong>
            <span class="hint">{t('settings.privateMessagesHint')}</span>
          </span>
          <input
            type="checkbox"
            role="switch"
            checked={settings.privateMessages}
            onchange={(event) => change('privateMessages', event.currentTarget.checked)}
          />
        </label>
      </li>

      <li class="row languages">
        <span class="text">
          <strong id="languages-label">{t('settings.screenLanguages')}</strong>
          <span class="hint">{t('settings.screenLanguagesHint')}</span>
        </span>
        <span class="choices" role="group" aria-labelledby="languages-label">
          {#each LANGUAGES as language (language.code)}
            {@const on = (settings.screenLanguages ?? []).includes(language.code)}
            <label class="choice">
              <input
                type="checkbox"
                checked={on}
                disabled={on && settings.screenLanguages.length === 1}
                onchange={(event) => toggleLanguage(language.code, event.currentTarget.checked)}
              />
              {language.label}
            </label>
          {/each}
        </span>
      </li>
    </ul>
    <p class="hint footer">{t('settings.untilRestart')}</p>

    <section class="danger" aria-labelledby="danger-label">
      <span class="text">
        <strong id="danger-label">{t('settings.clearPlaylist')}</strong>
        <span class="hint">{t('settings.clearPlaylistHint')}</span>
      </span>
      <button type="button" class:armed disabled={room.clearing} onclick={clearPlaylist}>
        {room.clearing
          ? t('settings.clearing')
          : armed
            ? t('settings.clearPlaylistConfirm')
            : t('settings.clearPlaylist')}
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
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    padding: 0.6rem 0.75rem;
    border-radius: var(--radius);
    background: var(--panel-raised);
  }

  label.row {
    cursor: pointer;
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

  .footer {
    margin-top: 0.75rem;
  }

  input[type='checkbox'] {
    flex: none;
    width: 1.25rem;
    height: 1.25rem;
    accent-color: var(--accent);
  }

  /* The moods, like the languages, take the row's full width. */
  .moods-row {
    flex-direction: column;
    align-items: stretch;
  }

  .moods {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }

  .moods button {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.35rem 0.7rem;
    border-radius: 999px;
    border: 1px solid var(--line);
    background: var(--panel);
    color: inherit;
  }

  .moods button.active {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-ink);
    font-weight: 600;
  }

  /* The languages need the row's full width under their label. */
  .languages {
    flex-direction: column;
    align-items: stretch;
  }

  .choices {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem 0.9rem;
  }

  .choice {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    cursor: pointer;
  }

  .choice input {
    width: 1.1rem;
    height: 1.1rem;
  }

  .stepper {
    flex: none;
    display: flex;
    align-items: center;
    gap: 0.35rem;
  }

  .stepper button {
    width: 2rem;
    height: 2rem;
    border-radius: 999px;
    border: 1px solid var(--line);
    background: var(--panel);
    color: inherit;
    font-size: 1rem;
  }

  .stepper button:disabled {
    opacity: 0.4;
  }

  output {
    min-width: 5.5rem;
    text-align: center;
    font-variant-numeric: tabular-nums;
  }

  /* Set apart from the settings: this one cannot be undone. */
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
    opacity: 0.6;
  }

  @media (max-width: 48rem) {
    .grip {
      display: block;
    }
  }
</style>
