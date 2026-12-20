<script>
  // Make yourself recognisable: your name, a drawing of yourself and a few
  // labels. It is how someone joins (first: the name is required, there is
  // no skipping it, and the "how it works" card follows), and it opens again
  // from your chip in the bar. Everything here is public.
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';
  import { decode, encode } from './drawing.js';
  import { GROUPS, SPEAK, tagsIn, toggle } from './tags.js';
  import DrawPad from './DrawPad.svelte';

  let { first = false } = $props();

  const selfId = room.self?.id ?? '';
  // A plain copy: what the room holds is reactive state (a proxy), which
  // structuredClone refuses, so it would break as soon as a drawing exists.
  const startStrokes = decode($state.snapshot(room.drawings[selfId]));
  const startTags = $state.snapshot(room.self?.tags ?? []);
  // Before a name is chosen the server's is a placeholder (guest-ab12): the
  // field starts empty, so everyone types their own.
  const startName = first ? '' : (room.self?.name ?? '');

  let strokes = $state(structuredClone(startStrokes));
  let selected = $state([...startTags]);
  let name = $state(startName);
  /** @type {HTMLInputElement | undefined} */
  let nameInput = $state();

  $effect(() => {
    if (first) nameInput?.focus();
  });

  function tap(code) {
    selected = toggle(selected, code);
  }

  function done(event) {
    event?.preventDefault();
    if (first && !name.trim()) return;
    // The name first: it is what makes someone part of the room.
    if (name.trim() && name.trim() !== startName) {
      room.setName(name);
    }
    if (JSON.stringify(strokes) !== JSON.stringify(startStrokes)) {
      room.setDrawing(encode(strokes));
    }
    if (JSON.stringify(selected) !== JSON.stringify(startTags)) {
      room.setTags(selected);
    }
    room.profileOpen = false;
  }
</script>

<div class="backdrop"></div>

<div class="panel" role="dialog" aria-modal="true" aria-label={t('profile.title')}>
  <!-- A form, so Enter in the name field is Done. -->
  <form class="contents" onsubmit={done}>
    <h2>{t('profile.title')}</h2>

    <!-- Only the middle scrolls: the title and the buttons stay on screen
         however short the phone. -->
    <div class="scroll">
      <input
        bind:this={nameInput}
        class="name"
        bind:value={name}
        aria-label={t('name.label')}
        placeholder={t('name.placeholder')}
        maxlength="32"
        autocomplete="nickname"
        spellcheck="false"
        required={first}
      />
      {#if first && room.isAdmin}
        <p class="role">{t('name.admin')}</p>
      {/if}

      <DrawPad bind:strokes userId={selfId} />

      <div class="labels">
        {#each GROUPS as group (group)}
          <div class="group">
            <span class="group-name">{t(`tagGroup.${group}`)}</span>
            <div class="chips">
              {#each tagsIn(group) as tag (tag.code)}
                <!-- Flags speak for themselves: just the flag, its words as a tooltip. -->
                <button
                  type="button"
                  class="chip"
                  class:flag={group === SPEAK}
                  class:on={selected.includes(tag.code)}
                  aria-pressed={selected.includes(tag.code)}
                  aria-label={group === SPEAK ? t(`tag.${tag.code}`) : undefined}
                  title={group === SPEAK ? t(`tag.${tag.code}`) : undefined}
                  onclick={() => tap(tag.code)}
                >
                  {tag.emoji}{#if group !== SPEAK}&nbsp;{t(`tag.${tag.code}`)}{/if}
                </button>
              {/each}
            </div>
          </div>
        {/each}
      </div>
    </div>

    <div class="buttons">
      {#if !first}
        <button type="button" class="secondary" onclick={() => (room.profileOpen = false)}>
          {t('profile.skip')}
        </button>
      {/if}
      <button type="submit" class="primary" disabled={!name.trim()}>{t('profile.done')}</button>
    </div>
  </form>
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
    width: min(46rem, calc(100vw - 1rem));
    max-height: calc(100dvh - 1.5rem);
    overflow: hidden;
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: var(--radius);
    padding: 1rem 0.9rem;
    box-shadow: 0 1rem 3rem rgb(0 0 0 / 55%);
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    overscroll-behavior: contain;
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    /* Room for focus rings, which overflow would otherwise clip. */
    padding: 0.2rem;
    margin: -0.2rem;
  }

  /* Wide enough: the pad on the left, the labels beside it, the name across
     the top, so the whole card fits without scrolling. */
  @media (min-width: 44rem) {
    .scroll {
      display: grid;
      grid-template-columns: auto 1fr;
      align-items: start;
      gap: 0.9rem 1.25rem;
    }

    .scroll .name {
      grid-column: 1 / -1;
    }
  }

  .buttons {
    flex: none;
    padding-top: 0.6rem;
    border-top: 1px solid var(--line);
  }

  h2 {
    margin: 0;
    font-size: 1.05rem;
    text-align: center;
  }

  .name {
    align-self: center;
    width: min(16rem, 100%);
    background: var(--panel);
    border: 1px solid var(--line);
    border-radius: 0.5rem;
    padding: 0.5rem 0.7rem;
    text-align: center;
    font-weight: 600;
  }

  .name:focus {
    border-color: var(--accent);
  }

  .group {
    margin-bottom: 0.5rem;
  }

  .group-name {
    display: block;
    font-size: 0.78em;
    color: var(--dim);
    margin-bottom: 0.25rem;
  }

  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.3rem;
  }

  .chip {
    background: var(--panel);
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 0.25rem 0.65rem;
    font-size: 0.85em;
    color: var(--fg);
  }

  .chip.flag {
    font-size: 1.15em;
    padding: 0.15rem 0.5rem;
  }

  .chip.on {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--accent) 22%, var(--panel));
    font-weight: 600;
  }

  .buttons {
    display: flex;
    gap: 0.5rem;
    justify-content: flex-end;
  }

  .primary {
    background: var(--accent);
    color: var(--accent-ink);
    border: 0;
    border-radius: 999px;
    padding: 0.5rem 1.2rem;
    font-weight: 600;
  }

  .contents {
    display: contents;
  }

  .primary:disabled {
    opacity: 0.45;
    cursor: default;
  }

  .role {
    margin: -0.4rem 0 0;
    font-size: 0.78em;
    color: var(--accent);
    text-align: center;
  }

  .secondary {
    background: transparent;
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 0.5rem 1rem;
    color: var(--fg);
  }
</style>
