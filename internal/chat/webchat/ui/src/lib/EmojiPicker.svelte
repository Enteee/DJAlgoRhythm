<script>
  // A compact picker: a curated row for the common cases, plus a free-text box
  // so any emoji at all can be used.
  //
  // Every emoji that votes a song up or down is reachable from here, because an
  // opinion you have to type out is one most people will not bother to give.
  // The rest are ordinary conversation and leave the queue alone.
  const QUICK = ['👍', '🔥', '❤️', '🎉', '💃', '👏', '🙌', '👎', '😴', '💩', '😂', '🤔'];

  import { t } from './i18n.svelte.js';

  let { onpick, onclose } = $props();

  let custom = $state('');

  function pick(emoji) {
    const trimmed = emoji.trim();
    if (!trimmed) return;
    onpick(trimmed);
    custom = '';
    onclose?.();
  }
</script>

<div class="picker" role="dialog" aria-label={t('emoji.dialogLabel')}>
  <div class="quick">
    {#each QUICK as emoji (emoji)}
      <button type="button" aria-label={t('emoji.react', { emoji })} onclick={() => pick(emoji)}>
        {emoji}
      </button>
    {/each}
  </div>
  <form
    class="custom"
    onsubmit={(event) => {
      event.preventDefault();
      pick(custom);
    }}
  >
    <input
      bind:value={custom}
      placeholder={t('emoji.customPlaceholder')}
      aria-label={t('emoji.customLabel')}
      maxlength="8"
    />
    <button type="submit">{t('emoji.add')}</button>
  </form>
</div>

<style>
  /* Placement is the layer's job (see .picker-layer in App.svelte); this is
     only the panel itself. */
  .picker {
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: var(--radius);
    padding: 0.5rem;
    box-shadow: 0 0.5rem 1.5rem rgb(0 0 0 / 45%);
    width: max-content;
    max-width: min(20rem, calc(100vw - 2rem));
  }

  .quick {
    display: flex;
    flex-wrap: wrap;
    gap: 0.2rem;
  }

  .quick button {
    background: transparent;
    border: 0;
    border-radius: 0.4rem;
    padding: 0.25rem 0.35rem;
    font-size: 1.15rem;
  }

  .quick button:hover {
    background: var(--line);
  }

  .custom {
    display: flex;
    gap: 0.3rem;
    margin-top: 0.4rem;
    padding-top: 0.4rem;
    border-top: 1px solid var(--line);
  }

  .custom input {
    flex: 1;
    min-width: 0;
    background: var(--panel);
    border: 1px solid var(--line);
    border-radius: 0.4rem;
    padding: 0.25rem 0.4rem;
  }

  .custom button {
    background: var(--line);
    border: 0;
    border-radius: 0.4rem;
    padding: 0.25rem 0.6rem;
    font-size: 0.85em;
  }
</style>
