<script>
  import QRCode from 'qrcode';
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';
  import { wifiPayload } from './wifi.js';

  let { onclose } = $props();

  // Which link the QR code shows. Guests only ever have one.
  let showing = $state('guest');

  const link = $derived(showing === 'admin' ? room.invites?.admin : room.invites?.guest);

  // With a WiFi of its own (the appliance) a guest is invited by the network,
  // not a link: its captive portal opens the chat, and the link names an
  // address that only works from inside that WiFi anyway.
  const wifi = $derived(showing === 'guest' && room.wifi?.ssid ? room.wifi : null);
  const qrText = $derived(wifi ? wifiPayload(wifi) : link);

  let qr = $state('');
  let copied = $state(false);

  $effect(() => {
    if (!qrText) {
      qr = '';
      return;
    }

    // Rendered client-side, which keeps a QR dependency out of the Go binary.
    QRCode.toDataURL(qrText, {
      width: 512,
      margin: 1,
      color: { dark: '#0f1115', light: '#ffffff' },
    })
      .then((url) => (qr = url))
      .catch(() => (qr = ''));
  });

  async function copy() {
    try {
      await navigator.clipboard.writeText(wifi ? wifi.psk : link);
      copied = true;
      setTimeout(() => (copied = false), 1500);
    } catch {
      room.flash('error.copyFailed');
    }
  }
</script>

<!-- Layout (sidebar on wide screens, drawer on narrow) is owned by App.svelte;
     this component is only the contents. -->
<div class="grip" aria-hidden="true"></div>

<header>
  <h2>{t('invite.title')}</h2>
  <button type="button" class="close" aria-label={t('invite.close')} onclick={onclose}>✕</button>
</header>

<div class="body">
  {#if room.invites?.admin}
    <div class="tabs" role="tablist">
      <button
        type="button"
        role="tab"
        aria-selected={showing === 'guest'}
        class:active={showing === 'guest'}
        onclick={() => (showing = 'guest')}
      >
        {t('invite.tabGuest')}
      </button>
      <button
        type="button"
        role="tab"
        aria-selected={showing === 'admin'}
        class:active={showing === 'admin'}
        onclick={() => (showing = 'admin')}
      >
        {t('invite.tabAdmin')}
      </button>
    </div>
  {/if}

  {#if showing === 'admin'}
    <p class="warn">{t('invite.adminWarning')}</p>
  {:else if wifi}
    <p class="hint">{t('invite.wifiHint')}</p>
  {:else}
    <p class="hint">{t('invite.guestHint')}</p>
  {/if}

  {#if qr}
    <img
      class="qr"
      src={qr}
      alt={showing === 'admin'
        ? t('invite.qrAltAdmin')
        : wifi
          ? t('screen.wifiAlt', { ssid: wifi.ssid })
          : t('invite.qrAltGuest')}
    />
  {:else}
    <p class="hint">{t('invite.qrPending')}</p>
  {/if}

  {#if wifi}
    <dl class="creds">
      <dt>{t('wifi.name')}</dt>
      <dd>{wifi.ssid}</dd>
      {#if wifi.psk}
        <dt>{t('wifi.password')}</dt>
        <dd class="psk">{wifi.psk}</dd>
      {/if}
    </dl>
  {:else}
    <p class="link">{link}</p>
  {/if}

  {#if !wifi || wifi.psk}
    <button type="button" class="primary" onclick={copy}>
      {copied ? t('invite.copied') : wifi ? t('invite.copyPassword') : t('invite.copy')}
    </button>
  {/if}
</div>

<style>
  /* Drawer handle; only visible in the narrow-screen layout. */
  .grip {
    display: none;
    width: 2.5rem;
    height: 0.25rem;
    border-radius: 999px;
    background: var(--line);
    margin: 0.5rem auto 0;
    flex: none;
  }

  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0.75rem 1rem 0.5rem;
    flex: none;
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
    padding: 0.25rem 0.4rem;
  }

  .body {
    padding: 0 1rem 1rem;
    overflow-y: auto;
    text-align: center;
  }

  .tabs {
    display: flex;
    gap: 0.3rem;
    margin-bottom: 0.6rem;
  }

  .tabs button {
    flex: 1;
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 0.5rem;
    padding: 0.35rem;
    font-size: 0.9em;
  }

  .tabs button.active {
    border-color: var(--accent);
    color: var(--accent);
  }

  .qr {
    /* Shrinks with the container so it never overflows a narrow drawer. */
    width: 100%;
    max-width: 15rem;
    aspect-ratio: 1;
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

  /* Label above value, so nobody types the network name as the password. */
  .creds {
    margin: 0.5rem 0;
  }

  .creds dt {
    font-size: 0.72em;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: var(--dim);
    margin-top: 0.35rem;
  }

  .creds dd {
    margin: 0;
    font-weight: 600;
  }

  .psk {
    font-family: ui-monospace, monospace;
    user-select: all;
    overflow-wrap: anywhere;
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
    padding: 0.5rem 1rem;
    font-weight: 600;
    width: 100%;
  }

  @media (max-width: 48rem) {
    .grip {
      display: block;
    }
  }
</style>
