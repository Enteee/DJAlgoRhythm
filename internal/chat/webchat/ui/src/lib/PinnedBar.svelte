<script>
  // The messages an admin pinned, on top of the chat and on the big screen,
  // until an admin unpins them. Each is a short card: who said it and what,
  // clamped, since the whole message is still in the chat where it was said.
  // A card is one button (tapping it jumps there), so the bot's links read as
  // their labels here and stay clickable in the message itself.
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';
  import { linkify } from './markup.js';
  import Avatar from './Avatar.svelte';
  import botPicture from './bot.png';
  import { fade, fly } from 'svelte/transition';
  import { flip } from 'svelte/animate';

  /** How long a pin takes to arrive, leave, or move up for another. */
  const PIN_MOTION_MS = 300;
  /** How far, in px, a new pin drops in as it fades in. */
  const PIN_DROP_PX = 8;
  const motion =
    typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 1;

  // readonly is the big screen: nothing to press, nobody to unpin.
  // onselect(id) is called when someone taps a pin.
  let { pins, readonly = false, onselect } = $props();

  const canUnpin = $derived(!readonly && room.isAdmin);

  /** What a pin says: bold kept, links flattened to their labels. */
  function partsOf(message) {
    return message.kind === 'bot' ? linkify(message.text) : [{ text: message.text }];
  }
</script>

{#snippet content(pin)}
  <span class="mark" aria-hidden="true">📌</span>
  {#if pin.kind === 'bot'}
    <Avatar userId="" name={pin.senderName} picture={botPicture} size="1.4em" />
  {:else}
    <Avatar userId={pin.senderId} name={pin.senderName} drawing={room.drawings[pin.senderId]} size="1.4em" />
  {/if}
  <span class="body">
    <span class="who">{pin.senderName}</span>
    <span class="text"
      >{#each partsOf(pin) as part, index (index)}{#if part.strong}<strong>{part.text}</strong
          >{:else}{part.text}{/if}{/each}</span
    >
  </span>
{/snippet}

{#if pins.length > 0}
  <section class="pinned" class:readonly aria-label={t('pinned.title')}>
    {#each pins as pin (pin.id)}
      <article
        class="pin"
        in:fly={{ y: -PIN_DROP_PX, duration: PIN_MOTION_MS * motion }}
        out:fade={{ duration: PIN_MOTION_MS * motion }}
        animate:flip={{ duration: PIN_MOTION_MS * motion }}
      >
        {#if readonly}
          <div class="card">{@render content(pin)}</div>
        {:else}
          <button type="button" class="card" onclick={() => onselect?.(pin.id)}>{@render content(pin)}</button>
        {/if}
        {#if canUnpin}
          <button
            type="button"
            class="unpin"
            aria-label={t('pinned.unpin')}
            title={t('pinned.unpin')}
            onclick={() => room.unpin(pin.id)}>✕</button
          >
        {/if}
      </article>
    {/each}
  </section>
{/if}

<style>
  .pinned {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
  }

  .pin {
    display: flex;
    align-items: stretch;
    border: 1px solid color-mix(in srgb, var(--accent) 55%, transparent);
    border-radius: var(--radius);
    background: color-mix(in srgb, var(--accent) 12%, var(--panel));
    box-shadow: 0 0.3rem 1rem rgb(0 0 0 / 25%);
  }

  .card {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: flex-start;
    gap: 0.5em;
    padding: 0.45em 0.7em;
    margin: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
  }

  button.card {
    cursor: pointer;
  }

  .mark {
    line-height: 1.4;
  }

  .body {
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  .who {
    font-size: 0.8em;
    font-weight: 600;
    color: var(--accent);
  }

  /* Two lines on a phone: the pins must leave room for the chat. */
  .text {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    overflow-wrap: anywhere;
  }

  /* A wall has room, and nobody can tap through to the rest. */
  .readonly .text {
    -webkit-line-clamp: 4;
    line-clamp: 4;
  }

  .unpin {
    flex: none;
    align-self: flex-start;
    margin: 0.25em;
    padding: 0.2em 0.5em;
    border: 0;
    border-radius: 999px;
    background: none;
    color: var(--dim);
  }

  .unpin:hover,
  .unpin:focus-visible {
    background: var(--line);
    color: var(--fg);
  }
</style>
