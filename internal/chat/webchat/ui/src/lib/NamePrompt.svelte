<script>
  import { room } from './room.svelte.js';

  // Pre-filled with the generated placeholder so pressing Enter is a valid
  // answer; people who do not care are not blocked by a required field.
  let name = $state(room.self?.name ?? '');

  /** @type {HTMLInputElement | undefined} */
  let input = $state();

  $effect(() => {
    input?.select();
  });

  function submit(event) {
    event.preventDefault();
    if (!name.trim()) return;
    room.setName(name);
  }
</script>

<div class="backdrop"></div>

<form class="panel" onsubmit={submit} aria-label="Choose a display name">
  <h2>What should we call you?</h2>
  <p class="hint">Everyone in the room sees this. You can change it later.</p>

  <input
    bind:this={input}
    bind:value={name}
    aria-label="Display name"
    maxlength="32"
    autocomplete="off"
    spellcheck="false"
  />

  <button type="submit" class="primary" disabled={!name.trim()}>Join the chat</button>

  {#if room.isAdmin}
    <p class="role">You joined through the admin link.</p>
  {/if}
</form>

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
    width: min(20rem, calc(100vw - 2rem));
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: var(--radius);
    padding: 1.25rem;
    text-align: center;
    box-shadow: 0 1rem 3rem rgb(0 0 0 / 55%);
  }

  h2 {
    margin: 0 0 0.25rem;
    font-size: 1.05rem;
  }

  .hint {
    margin: 0 0 0.9rem;
    font-size: 0.82em;
    color: var(--dim);
  }

  input {
    width: 100%;
    background: var(--panel);
    border: 1px solid var(--line);
    border-radius: 0.5rem;
    padding: 0.55rem 0.7rem;
    text-align: center;
    margin-bottom: 0.75rem;
  }

  input:focus {
    border-color: var(--accent);
  }

  .primary {
    width: 100%;
    background: var(--accent);
    color: var(--accent-ink);
    border: 0;
    border-radius: 0.5rem;
    padding: 0.55rem 1rem;
    font-weight: 600;
  }

  .primary:disabled {
    opacity: 0.45;
    cursor: default;
  }

  .role {
    margin: 0.75rem 0 0;
    font-size: 0.78em;
    color: var(--accent);
  }
</style>
