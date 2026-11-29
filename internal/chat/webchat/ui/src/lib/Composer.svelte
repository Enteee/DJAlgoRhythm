<script>
  import { room } from './room.svelte.js';

  let text = $state('');
  /** @type {HTMLInputElement | undefined} */
  let input = $state();

  // Focusing the box when a reply starts saves a tap on mobile.
  $effect(() => {
    if (room.replyTo) {
      input?.focus();
    }
  });

  function submit(event) {
    event.preventDefault();
    room.post(text);
    text = '';
  }
</script>

{#if room.replyTo}
  <div class="replying">
    <span class="label">Replying to</span>
    <span class="who">
      {room.replyTo.kind === 'bot' ? 'DJAlgoRhythm' : room.replyTo.senderName}
    </span>
    <span class="excerpt">{room.replyTo.text}</span>
    <button type="button" aria-label="Cancel reply" onclick={() => room.cancelReply()}>✕</button>
  </div>
{/if}

<form onsubmit={submit}>
  <input
    bind:this={input}
    bind:value={text}
    oninput={() => room.signalTyping()}
    placeholder="Request a song, or just chat…"
    aria-label="Message"
    autocomplete="off"
    maxlength="2000"
  />
  <button type="submit" disabled={!text.trim()}>Send</button>
</form>

<style>
  .replying {
    display: flex;
    align-items: baseline;
    gap: 0.35rem;
    padding: 0.35rem 0.75rem;
    border-top: 1px solid var(--line);
    background: var(--panel);
    font-size: 0.82em;
    color: var(--dim);
  }

  .replying .who {
    font-weight: 600;
    color: var(--fg);
  }

  .replying .excerpt {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .replying button {
    background: transparent;
    border: 0;
    color: var(--dim);
  }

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
