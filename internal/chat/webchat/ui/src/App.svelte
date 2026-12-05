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

  // Escape closes the invites from anywhere, which matters most for the
  // narrow-screen drawer where the scrim is the only other way out.
  $effect(() => {
    function onKey(event) {
      if (event.key === 'Escape') {
        invitesOpen = false;
      }
    }

    window.addEventListener('keydown', onKey);

    return () => window.removeEventListener('keydown', onKey);
  });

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

  <button
    type="button"
    class="chip"
    class:active={invitesOpen}
    aria-expanded={invitesOpen}
    onclick={() => (invitesOpen = !invitesOpen)}
  >
    Invite
  </button>
</header>

{#if room.notice}
  <p class="notice" role="status">{room.notice}</p>
{/if}

<!-- Row on wide screens so the chat and the invites are both usable at once;
     stacked on narrow screens, where the invites become a bottom drawer. -->
<div class="body">
  <div class="chat">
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
  </div>

  {#if invitesOpen}
    <!-- Only rendered as a dimming layer in the drawer layout; see the media query. -->
    <div
      class="scrim"
      role="button"
      tabindex="-1"
      aria-label="Close invites"
      onclick={() => (invitesOpen = false)}
      onkeydown={(event) => event.key === 'Escape' && (invitesOpen = false)}
    ></div>

    <aside class="invites">
      <InvitePanel onclose={() => (invitesOpen = false)} />
    </aside>
  {/if}
</div>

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

  .chip.active {
    border-color: var(--accent);
    color: var(--accent);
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

  .body {
    display: flex;
    flex: 1;
    /* Without this the flex children refuse to shrink and the chat log stops
       scrolling, pushing the composer off-screen. */
    min-height: 0;
  }

  .chat {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-width: 0;
    min-height: 0;
  }

  /* Wide screens: a real column beside the chat, which keeps both visible
     instead of floating over the conversation. */
  .invites {
    flex: 0 0 21rem;
    width: 21rem;
    display: flex;
    flex-direction: column;
    min-height: 0;
    background: var(--panel);
    border-left: 1px solid var(--line);
  }

  .scrim {
    display: none;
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

  /* Narrow screens: the invites become a bottom drawer over the chat, because
     a 21rem column leaves no room for the conversation. */
  @media (max-width: 48rem) {
    .scrim {
      display: block;
      position: fixed;
      inset: 0;
      background: rgb(0 0 0 / 55%);
      border: 0;
      z-index: 10;
    }

    .invites {
      position: fixed;
      left: 0;
      right: 0;
      bottom: 0;
      width: auto;
      flex: none;
      z-index: 11;
      max-height: 85dvh;
      border-left: 0;
      border-top: 1px solid var(--line);
      border-radius: var(--radius) var(--radius) 0 0;
      padding-bottom: env(safe-area-inset-bottom);
      box-shadow: 0 -0.5rem 2rem rgb(0 0 0 / 45%);
    }
  }
</style>
