<script>
  import QRCode from 'qrcode';
  import { room } from './room.svelte.js';

  let { onclose } = $props();

  // Which link the QR code shows. Guests only ever have one.
  let showing = $state('guest');

  const link = $derived(showing === 'admin' ? room.invites?.admin : room.invites?.guest);

  let qr = $state('');
  let copied = $state(false);

  $effect(() => {
    if (!link) {
      qr = '';
      return;
    }

    // Rendered client-side, which keeps a QR dependency out of the Go binary.
    QRCode.toDataURL(link, {
      width: 320,
      margin: 1,
      color: { dark: '#0f1115', light: '#ffffff' },
    })
      .then((url) => (qr = url))
      .catch(() => (qr = ''));
  });

  async function copy() {
    try {
      await navigator.clipboard.writeText(link);
      copied = true;
      setTimeout(() => (copied = false), 1500);
    } catch {
      room.flash('Could not copy; select the link and copy it manually.');
    }
  }
</script>

<div
  class="backdrop"
  role="button"
  tabindex="-1"
  aria-label="Close"
  onclick={onclose}
  onkeydown={(event) => event.key === 'Escape' && onclose()}
></div>

<div class="panel" role="dialog" aria-label="Invite people">
  <header>
    <h2>Invite people</h2>
    <button type="button" class="close" aria-label="Close" onclick={onclose}>✕</button>
  </header>

  {#if room.invites?.admin}
    <div class="tabs" role="tablist">
      <button
        type="button"
        role="tab"
        aria-selected={showing === 'guest'}
        class:active={showing === 'guest'}
        onclick={() => (showing = 'guest')}
      >
        Guest
      </button>
      <button
        type="button"
        role="tab"
        aria-selected={showing === 'admin'}
        class:active={showing === 'admin'}
        onclick={() => (showing = 'admin')}
      >
        Admin
      </button>
    </div>
  {/if}

  {#if showing === 'admin'}
    <p class="warn">
      The admin link grants playback control and priority requests. Share it only with people you
      trust. It stops working when the server restarts.
    </p>
  {:else}
    <p class="hint">Anyone who scans this can join the room and request songs.</p>
  {/if}

  {#if qr}
    <img class="qr" src={qr} alt={`QR code for the ${showing} invite link`} />
  {:else}
    <p class="hint">Preparing the QR code…</p>
  {/if}

  <p class="link">{link}</p>

  <button type="button" class="primary" onclick={copy}>
    {copied ? 'Copied' : 'Copy link'}
  </button>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    background: rgb(0 0 0 / 55%);
    border: 0;
    z-index: 10;
  }

  .panel {
    position: fixed;
    z-index: 11;
    inset: auto 50% auto 50%;
    top: 50%;
    translate: 50% -50%;
    width: min(22rem, calc(100vw - 2rem));
    max-height: calc(100dvh - 2rem);
    overflow-y: auto;
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: var(--radius);
    padding: 1rem;
    text-align: center;
    box-shadow: 0 1rem 3rem rgb(0 0 0 / 55%);
  }

  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 0.5rem;
  }

  h2 {
    margin: 0;
    font-size: 1rem;
  }

  .close {
    background: transparent;
    border: 0;
    color: var(--dim);
    font-size: 1rem;
  }

  .tabs {
    display: flex;
    gap: 0.3rem;
    margin-bottom: 0.6rem;
  }

  .tabs button {
    flex: 1;
    background: var(--panel);
    border: 1px solid var(--line);
    border-radius: 0.5rem;
    padding: 0.3rem;
    font-size: 0.9em;
  }

  .tabs button.active {
    border-color: var(--accent);
    color: var(--accent);
  }

  .qr {
    width: 100%;
    max-width: 16rem;
    height: auto;
    border-radius: 0.5rem;
    background: #fff;
    display: block;
    margin: 0.5rem auto;
  }

  .link {
    font-size: 0.78em;
    color: var(--dim);
    overflow-wrap: anywhere;
    margin: 0.5rem 0;
    user-select: all;
  }

  .hint {
    font-size: 0.82em;
    color: var(--dim);
    margin: 0.3rem 0;
  }

  .warn {
    font-size: 0.82em;
    color: #f0d9a8;
    background: #3a2c12;
    border-radius: 0.5rem;
    padding: 0.4rem 0.55rem;
    margin: 0.3rem 0;
    text-align: left;
  }

  .primary {
    background: var(--accent);
    color: var(--accent-ink);
    border: 0;
    border-radius: 0.5rem;
    padding: 0.45rem 1rem;
    font-weight: 600;
    width: 100%;
  }
</style>
