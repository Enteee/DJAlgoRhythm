<script>
  // How the room works, in three lines: shown once right after someone's
  // first name (the server says when), and again from the ? in the bar.
  // Styled like the name prompt, so the two read as one step after the other.
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';

  /** @type {HTMLButtonElement | undefined} */
  let go = $state();

  $effect(() => {
    go?.focus();
  });

  const rows = $derived([
    { icon: '🎵', label: t('welcome.askLabel'), text: t('welcome.askText') },
    { icon: '🔗', label: t('welcome.linkLabel'), text: t('welcome.linkText') },
    // Names the real button, in whatever language the bar is in.
    { icon: '🗳️', label: t('welcome.voteLabel'), text: t('welcome.voteText', { queue: t('bar.queue') }) },
  ]);

  function onkeydown(event) {
    if (event.key === 'Escape') room.closeWelcome();
  }
</script>

<svelte:window {onkeydown} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="backdrop" onclick={() => room.closeWelcome()}></div>

<div class="panel" role="dialog" aria-modal="true" aria-labelledby="welcome-title">
  <h2 id="welcome-title">{t('welcome.title')}</h2>

  <ul>
    {#each rows as row (row.icon)}
      <li>
        <span class="icon" aria-hidden="true">{row.icon}</span>
        <span class="about">
          <strong>{row.label}</strong>
          <span>{row.text}</span>
        </span>
      </li>
    {/each}
  </ul>

  <p class="hint">{t('welcome.help')}</p>

  <button bind:this={go} type="button" class="primary" onclick={() => room.closeWelcome()}>
    {t('welcome.go')}
  </button>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    background: rgb(0 0 0 / 70%);
    z-index: 20;
  }

  .panel {
    position: fixed;
    z-index: 21;
    left: 50%;
    top: 50%;
    translate: -50% -50%;
    width: min(22rem, calc(100vw - 2rem));
    max-height: calc(100dvh - 2rem);
    overflow-y: auto;
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: var(--radius);
    padding: 1.25rem;
    box-shadow: 0 1rem 3rem rgb(0 0 0 / 55%);
    animation: rise 0.25s ease-out;
  }

  h2 {
    margin: 0 0 0.9rem;
    font-size: 1.1rem;
    text-align: center;
  }

  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  li {
    display: flex;
    align-items: flex-start;
    gap: 0.75rem;
  }

  .icon {
    flex: none;
    font-size: 1.6rem;
    line-height: 1;
  }

  .about {
    display: flex;
    flex-direction: column;
    gap: 0.1rem;
    font-size: 0.9em;
    line-height: 1.35;
  }

  strong {
    color: var(--accent);
  }

  .hint {
    margin: 0.9rem 0;
    font-size: 0.82em;
    color: var(--dim);
    text-align: center;
  }

  .primary {
    width: 100%;
    background: var(--accent);
    color: var(--accent-ink);
    border: 0;
    border-radius: 0.5rem;
    padding: 0.6rem 1rem;
    font-weight: 600;
  }

  @keyframes rise {
    from {
      opacity: 0;
      translate: -50% -45%;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .panel {
      animation: none;
    }
  }
</style>
