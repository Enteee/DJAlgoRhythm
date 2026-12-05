<script>
  import Composer from './lib/Composer.svelte';
  import InvitePanel from './lib/InvitePanel.svelte';
  import Message from './lib/Message.svelte';
  import NamePrompt from './lib/NamePrompt.svelte';
  import { room } from './lib/room.svelte.js';

  /** How close to the bottom still counts as "following the conversation". */
  const STICK_THRESHOLD_PX = 120;

  let invitesOpen = $state(false);
  let renaming = $state(false);
  let draftName = $state('');
  /** @type {HTMLElement | undefined} */
  let log = $state();

  room.connect();

  // Follow new messages, but do not yank the view away from someone reading
  // back through the history.
  $effect(() => {
    // Touch the length so this re-runs whenever a message arrives.
    void room.messages.length;

    if (!log) return;

    const distance = log.scrollHeight - log.scrollTop - log.clientHeight;
    if (distance < STICK_THRESHOLD_PX) {
      log.scrollTop = log.scrollHeight;
    }
  });

  function startRename() {
    draftName = room.self?.name ?? '';
    renaming = true;
  }

  function commitRename(event) {
    event.preventDefault();
    room.setName(draftName);
    renaming = false;
  }

  const typingLabel = $derived.by(() => {
    const names = room.typingNames;
    if (names.length === 0) return '';
    if (names.length === 1) return `${names[0]} is typing…`;
    if (names.length === 2) return `${names[0]} and ${names[1]} are typing…`;
    return 'several people are typing…';
  });
</script>

<header class="bar">
  <strong>DJAlgoRhythm</strong>

  {#if !room.connected}
    <span class="status offline">reconnecting…</span>
  {/if}

  <span class="present" title={room.presence.map((u) => u.name).join(', ')}>
    {room.presence.length} online
  </span>

  <div class="spacer"></div>

  {#if renaming}
    <form class="rename" onsubmit={commitRename}>
      <!-- svelte-ignore a11y_autofocus -->
      <input
        bind:value={draftName}
        aria-label="Your display name"
        maxlength="32"
        autofocus
        onblur={() => (renaming = false)}
      />
    </form>
  {:else}
    <button type="button" class="chip" onclick={startRename}>
      {room.self?.name ?? '…'}
      {#if room.isAdmin}<span class="admin">admin</span>{/if}
    </button>
  {/if}

  <button type="button" class="chip" onclick={() => (invitesOpen = true)}>Invite</button>
</header>

{#if room.notice}
  <p class="notice" role="status">{room.notice}</p>
{/if}

<main bind:this={log}>
  {#if room.messages.length === 0}
    <p class="empty">
      Say hello, or name a song. Spotify links go straight in; anything else gets matched for you.
    </p>
  {/if}

  {#each room.messages as message (message.id)}
    <Message {message} />
  {/each}
</main>

<p class="typing" aria-live="polite">{typingLabel}</p>

<Composer />

{#if invitesOpen}
  <InvitePanel onclose={() => (invitesOpen = false)} />
{/if}

<!-- Asked once per session, as soon as the room reports an unchosen name. -->
{#if room.self && !room.self.named}
  <NamePrompt />
{/if}

<style>
  .bar {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.55rem 0.75rem;
    padding-top: max(0.55rem, env(safe-area-inset-top));
    border-bottom: 1px solid var(--line);
    background: var(--panel);
    flex-wrap: wrap;
  }

  .bar strong {
    color: var(--accent);
  }

  .spacer {
    flex: 1;
  }

  .present {
    font-size: 0.8em;
    color: var(--dim);
  }

  .status.offline {
    font-size: 0.8em;
    color: #f0d9a8;
  }

  .chip {
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 0.2rem 0.65rem;
    font-size: 0.85em;
    display: inline-flex;
    gap: 0.35rem;
    align-items: center;
  }

  .admin {
    background: var(--accent);
    color: var(--accent-ink);
    border-radius: 999px;
    padding: 0 0.35rem;
    font-size: 0.85em;
    font-weight: 600;
  }

  .rename input {
    background: var(--panel-raised);
    border: 1px solid var(--accent);
    border-radius: 999px;
    padding: 0.2rem 0.65rem;
    font-size: 0.85em;
    width: 9rem;
  }

  .notice {
    margin: 0;
    padding: 0.4rem 0.75rem;
    background: #3a2c12;
    color: #f0d9a8;
    font-size: 0.83em;
  }

  main {
    flex: 1;
    overflow-y: auto;
    padding: 0.75rem;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    scroll-behavior: smooth;
  }

  .empty {
    color: var(--dim);
    font-size: 0.9em;
    text-align: center;
    margin: auto;
    max-width: 24rem;
  }

  .typing {
    margin: 0;
    min-height: 1.15em;
    padding: 0 0.75rem;
    font-size: 0.8em;
    color: var(--dim);
  }
</style>
