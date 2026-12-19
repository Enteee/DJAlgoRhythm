<script>
  // The room's composer. While room.privateTo is set it writes privately to
  // that person instead: a bar above says so, and nobody is told you are
  // typing, since that would say to whom.
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';

  let text = $state('');

  const to = $derived(room.privateTo);

  function submit(event) {
    event.preventDefault();
    room.post(text);
    text = '';
  }

  function typed() {
    if (!to) room.signalTyping();
  }
</script>

{#if to}
  <div class="private-bar">
    <span class="to">{t('private.composerTo', { name: to.name })}</span>
    {#if !room.isHere(to.id)}
      <span class="away">{t('private.notHere', { name: to.name })}</span>
    {/if}
    <button
      type="button"
      class="leave"
      aria-label={t('private.backToRoom')}
      title={t('private.backToRoom')}
      onclick={() => room.stopPrivate()}>✕</button
    >
  </div>
{/if}

<form onsubmit={submit} class:private={!!to}>
  <input
    bind:value={text}
    oninput={typed}
    onkeydown={(event) => {
      if (event.key === 'Escape' && to) room.stopPrivate();
    }}
    placeholder={to ? t('private.placeholder', { name: to.name }) : t('composer.placeholder')}
    aria-label={to ? t('private.composerTo', { name: to.name }) : t('composer.label')}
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

  form.private {
    border-top: 0;
  }

  form.private input {
    border: 1px dashed var(--private);
  }

  .private-bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.25rem 0.6rem;
    padding: 0.4rem 0.75rem 0;
    border-top: 1px solid var(--line);
    font-size: 0.83em;
  }

  .to {
    color: var(--private);
    font-weight: 600;
  }

  .away {
    color: var(--dim);
  }

  .leave {
    margin-left: auto;
    background: transparent;
    border: 0;
    color: var(--dim);
    padding: 0.1rem 0.3rem;
  }

  button[type='submit'] {
    background: var(--accent);
    color: var(--accent-ink);
    border: 0;
    border-radius: 999px;
    padding: 0.55rem 1.1rem;
    font-weight: 600;
  }

  button[type='submit']:disabled {
    opacity: 0.45;
    cursor: default;
  }
</style>
