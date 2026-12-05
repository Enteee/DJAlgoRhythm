<script>
  import { CYCLE, LANGUAGES, i18n, t } from './i18n.svelte.js';
  import { room } from './room.svelte.js';

  function choose(event) {
    i18n.use(event.currentTarget.value);

    // The server renders bot messages per viewer, so it has to be told too —
    // and it replays the backlog in the new language when it is. Each later
    // turn of the rotation tells it through i18n.onAutoChange.
    room.setLang(i18n.lang);
  }
</script>

<!-- A native select rather than a custom popover: it gets keyboard and screen
     reader behaviour for free, a real wheel picker on a phone (which is where
     every guest is), and needs no placement code. The app already has popover
     machinery for the emoji picker; none of it is worth re-paying for five
     items. -->
<label class="lang">
  <span aria-hidden="true">🌐</span>
  <select value={i18n.cycling ? CYCLE : i18n.lang} aria-label={t('bar.language')} onchange={choose}>
    {#each LANGUAGES as language (language.code)}
      <option value={language.code}>{language.label}</option>
    {/each}
    <!-- Last, and the only entry whose label is translated: it names a mode
         rather than a language, so there is no endonym to use. While it is
         running the label turns over with everything else, which is a fair
         description of what it is doing. -->
    <option value={CYCLE}>🔁 {t('bar.languageCycle')}</option>
  </select>
</label>

<style>
  .lang {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 0.1rem 0.5rem;
    font-size: 0.85em;
  }

  .lang select {
    background: transparent;
    color: inherit;
    border: 0;
    font: inherit;
    /* The longest endonym is Schwiizerdütsch. Truncating it beats pushing the
       Queue and Invite chips onto a third row on a 320px phone. */
    max-width: 7rem;
  }
</style>
