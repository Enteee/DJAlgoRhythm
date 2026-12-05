<script>
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';

  let text = $state('');

  function submit(event) {
    event.preventDefault();
    room.post(text);
    text = '';
  }
</script>

<form onsubmit={submit}>
  <input
    bind:value={text}
    oninput={() => room.signalTyping()}
    placeholder={t('composer.placeholder')}
    aria-label={t('composer.label')}
    autocomplete="off"
    maxlength="2000"
  />
  <button type="submit" disabled={!text.trim()}>{t('common.send')}</button>
</form>

<style>
  form {
    display: flex;
    gap: 0.5rem;
    padding: 0.6rem 0.75rem;
    border-top: 1px solid var(--line);
    padding-bottom: max(0.6rem, env(safe-area-inset-bottom));
  }

  input {
    flex: 1;
    min-width: 0;
    background: var(--panel);
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 0.55rem 0.85rem;
  }

  button {
    background: var(--accent);
    color: var(--accent-ink);
    border: 0;
    border-radius: 999px;
    padding: 0.55rem 1.1rem;
    font-weight: 600;
  }

  button:disabled {
    opacity: 0.45;
    cursor: default;
  }
</style>
