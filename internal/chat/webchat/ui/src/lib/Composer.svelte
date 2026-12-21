<script>
  // The room's composer. While room.privateTo is set it writes privately to
  // that person instead: a bar above says so, and nobody is told you are
  // typing, since that would say to whom. Starting with @ suggests people;
  // picking one (or typing their whole name and a space) switches to them.
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';
  import { mentionQuery, resolveMention, settledMention, suggestPeople } from './private.js';

  let text = $state('');
  let input;
  /** The highlighted suggestion. */
  let active = $state(0);
  /** Escape hides the suggestions until the text changes. */
  let dismissed = $state(false);

  const to = $derived(room.privateTo);
  const query = $derived(to || dismissed ? null : mentionQuery(text));
  const suggestions = $derived(query === null ? [] : suggestPeople(room.messageablePeople, query));

  /** Writes privately to user from now on, keeping what follows their name. */
  function pick(user, rest = '') {
    room.startPrivate(user);
    text = rest;
    active = 0;
    input?.focus();
  }

  function submit(event) {
    event.preventDefault();
    if (!to) {
      // "@Mia see you at the bar", sent in one go.
      const mention = resolveMention(text, room.messageablePeople);
      if (mention) {
        pick(mention.user, mention.rest);
        if (!mention.rest) return;
      }
    }
    room.post(text);
    text = '';
  }

  function typed() {
    dismissed = false;
    active = 0;
    if (!to) {
      // A whole name and a space, and nobody else it could still be.
      const mention = settledMention(text, room.messageablePeople);
      if (mention) {
        pick(mention.user, mention.rest);
        return;
      }
      room.signalTyping();
    }
  }

  function keydown(event) {
    if (suggestions.length > 0) {
      if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
        event.preventDefault();
        const step = event.key === 'ArrowDown' ? 1 : -1;
        active = (active + step + suggestions.length) % suggestions.length;
        return;
      }
      if (event.key === 'Enter' || event.key === 'Tab') {
        event.preventDefault();
        pick(suggestions[active]);
        return;
      }
      if (event.key === 'Escape') {
        dismissed = true;
        return;
      }
    }
    if (to && (event.key === 'Escape' || (event.key === 'Backspace' && text === ''))) {
      room.stopPrivate();
    }
  }
</script>

{#if suggestions.length > 0}
  <ul class="suggestions" role="listbox" aria-label={t('private.suggestions')}>
    {#each suggestions as user, index (user.id)}
      <li role="option" aria-selected={index === active}>
        <button
          type="button"
          class:active={index === active}
          class:away={!room.isHere(user.id)}
          onmousedown={(event) => event.preventDefault()}
          onclick={() => pick(user)}
        >
          ✉️ {user.name}
        </button>
      </li>
    {/each}
  </ul>
{/if}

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
    bind:this={input}
    bind:value={text}
    oninput={typed}
    onkeydown={keydown}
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

  .suggestions {
    list-style: none;
    margin: 0;
    padding: 0.3rem 0.75rem 0;
    border-top: 1px solid var(--line);
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
  }

  .suggestions button {
    background: var(--panel-raised);
    border: 1px dashed var(--private);
    border-radius: 999px;
    padding: 0.25rem 0.7rem;
    color: var(--fg);
    font-size: 0.85em;
  }

  .suggestions button.active {
    background: var(--private-bg);
    color: var(--private);
    font-weight: 600;
  }

  .suggestions button.away {
    opacity: 0.6;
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
