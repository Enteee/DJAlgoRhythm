<script>
  // The party WiFi's devices, for admins on the appliance: who is connected,
  // and whether they may use the internet. A granted device -- a Chromecast,
  // or a phone setting one up -- gets internet and can reach other granted
  // devices; everyone else only ever sees the chat. The box does the work; this
  // panel only asks.
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';

  let { onclose } = $props();

  /** How often the list refreshes while open: devices come and go. */
  const REFRESH_MS = 5000;
  /** How long an armed button waits for its second tap. */
  const CONFIRM_MS = 4000;

  /** The MAC whose button was tapped once and now asks to confirm. */
  let armed = $state('');
  let armedTimer;

  $effect(() => {
    room.listDevices();
    const timer = setInterval(() => room.listDevices(), REFRESH_MS);

    return () => clearInterval(timer);
  });

  // Granted first, then connected, so the speakers sit at the top.
  const devices = $derived(
    [...room.devices].sort(
      (a, b) =>
        Number(b.granted) - Number(a.granted) ||
        Number(b.connected) - Number(a.connected) ||
        label(a).localeCompare(label(b)),
    ),
  );

  function label(device) {
    return device.hostname || device.vendor || device.mac;
  }

  function tap(device) {
    if (armed !== device.mac) {
      armed = device.mac;
      clearTimeout(armedTimer);
      armedTimer = setTimeout(() => (armed = ''), CONFIRM_MS);
      return;
    }

    armed = '';
    clearTimeout(armedTimer);
    room.setDeviceInternet(device.mac, !device.granted);
  }
</script>

<!-- Layout (sidebar on wide screens, drawer on narrow) is owned by App.svelte;
     this component is only the contents. -->
<div class="grip" aria-hidden="true"></div>

<header>
  <h2>{t('devices.title')}</h2>
  <button type="button" class="close" aria-label={t('devices.close')} onclick={onclose}>✕</button>
</header>

<ul class="body">
  {#if devices.length === 0}
    <li class="empty">{t('devices.empty')}</li>
  {/if}

  {#each devices as device (device.mac)}
    <li>
      <span
        class="dot"
        class:on={device.connected}
        title={device.connected ? t('devices.connected') : t('devices.away')}
      ></span>

      <span class="who">
        <span class="name">{label(device)}</span>
        <span class="detail">
          {device.mac}{#if device.ip}&nbsp;· {device.ip}{/if}
          {#if device.private}&nbsp;· {t('devices.private')}{/if}
          {#if device.hostname && device.vendor}&nbsp;· {device.vendor}{/if}
        </span>
      </span>

      <button
        type="button"
        class:granted={device.granted}
        class:armed={armed === device.mac}
        onclick={() => tap(device)}
      >
        {#if armed === device.mac}
          {device.granted ? t('devices.confirmRevoke') : t('devices.confirmGrant')}
        {:else if device.granted}
          {t('devices.internet')}
        {:else}
          {t('devices.noInternet')}
        {/if}
      </button>
    </li>
  {/each}
</ul>

<p class="hint">{t('devices.hint')}</p>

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
    list-style: none;
    margin: 0;
    padding: 0 1rem 0.5rem;
    overflow-y: auto;
    flex: 1;
    min-height: 0;
  }

  li {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding: 0.5rem 0;
    border-bottom: 1px solid var(--line);
  }

  li.empty {
    color: var(--dim);
    border: 0;
  }

  .dot {
    flex: none;
    width: 0.55rem;
    height: 0.55rem;
    border-radius: 50%;
    background: var(--line);
  }

  .dot.on {
    background: var(--accent);
  }

  .who {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  .name {
    overflow-wrap: anywhere;
  }

  .detail {
    font-size: 0.75em;
    color: var(--dim);
    font-family: ui-monospace, monospace;
    overflow-wrap: anywhere;
  }

  li button {
    flex: none;
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 0.5rem;
    padding: 0.25rem 0.6rem;
    font-size: 0.82em;
    color: var(--dim);
  }

  li button.granted {
    color: var(--accent);
    border-color: var(--accent);
  }

  li button.armed {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-ink);
    font-weight: 600;
  }

  .hint {
    font-size: 0.78em;
    color: var(--dim);
    margin: 0;
    padding: 0.5rem 1rem 1rem;
    flex: none;
  }

  @media (max-width: 48rem) {
    .grip {
      display: block;
    }
  }
</style>
