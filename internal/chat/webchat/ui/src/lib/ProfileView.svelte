<script>
  // One person's profile, from the people list: their drawing large, their
  // name in their own mark, every label written out, and what you can do
  // with them. ‹ › step through everyone in the list. All of it is public.
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';
  import { markBackground } from './mark.js';
  import Avatar from './Avatar.svelte';
  import TagChips from './TagChips.svelte';

  /** @type {{people: Array<{id: string, name: string, role: string, away?: boolean}>, onback: () => void, onwrite: () => void}} */
  let { people, onback, onwrite } = $props();

  const index = $derived(people.findIndex((person) => person.id === room.viewing));
  const person = $derived(people[index]);
  const isSelf = $derived(person?.id === room.self?.id);

  function step(delta) {
    if (people.length === 0) return;
    room.viewing = people[(index + delta + people.length) % people.length].id;
  }

  $effect(() => {
    // Gone from the list (left for good): back to the list.
    if (!person) onback();
  });
</script>

{#if person}
  <div class="profile" class:away={person.away}>
    <div class="nav">
      <button type="button" aria-label={t('people.previous')} onclick={() => step(-1)}>‹</button>
      <Avatar
        userId={person.id}
        name={person.name}
        drawing={room.drawings[person.id]}
        size="9rem"
        title={person.name}
      />
      <button type="button" aria-label={t('people.next')} onclick={() => step(1)}>›</button>
    </div>

    <h3>
      <span class="mark" style:background-image={markBackground(person.id)}>{person.name}</span>
      {#if isSelf}<span class="you">{t('people.you')}</span>{/if}
    </h3>
    {#if person.away}<p class="dim">{t('people.away')}</p>{/if}

    {#if room.tagsOf(person.id).length > 0}
      <TagChips codes={room.tagsOf(person.id)} words />
    {:else}
      <p class="dim">{t('people.noLabels')}</p>
    {/if}

    <div class="actions">
      {#if isSelf}
        <button type="button" onclick={() => (room.profileOpen = true)}>{t('profile.edit')}</button>
      {:else}
        {#if room.canMessage(person.id)}
          <button
            type="button"
            class="private"
            onclick={() => {
              room.startPrivate(person);
              onwrite();
            }}>{t('private.message')}</button
          >
        {/if}
        {#if room.privateOn}
          <button type="button" onclick={() => room.setBlock(person.id, !room.blocks(person.id))}>
            {room.blocks(person.id) ? t('private.unblock') : t('private.block')}
          </button>
        {/if}
        {#if room.isAdmin && room.drawings[person.id]}
          <button type="button" onclick={() => room.removeDrawing(person.id)}>{t('drawing.remove')}</button>
        {/if}
      {/if}
    </div>

    <button type="button" class="back" onclick={onback}>{t('people.backToList')}</button>
  </div>
{/if}

<style>
  .profile {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.6rem;
    padding: 0.5rem 1rem 1rem;
    overflow-y: auto;
    flex: 1;
    min-height: 0;
    text-align: center;
  }

  .profile.away :global(.avatar) {
    opacity: 0.55;
  }

  .nav {
    display: flex;
    align-items: center;
    gap: 0.75rem;
  }

  .nav button {
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 999px;
    width: 2.2rem;
    height: 2.2rem;
    font-size: 1.3rem;
    color: var(--fg);
  }

  h3 {
    margin: 0;
    font-size: 1.25rem;
  }

  .mark {
    background-clip: text;
    color: transparent;
    font-weight: 800;
  }

  .you,
  .dim {
    color: var(--dim);
    font-size: 0.85rem;
    margin: 0;
  }

  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
    justify-content: center;
  }

  .actions button {
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 0.35rem 0.85rem;
    font-size: 0.85em;
    color: var(--fg);
  }

  .actions .private {
    border-style: dashed;
    border-color: var(--private);
    color: var(--private);
  }

  .back {
    background: transparent;
    border: 0;
    color: var(--dim);
    text-decoration: underline;
  }
</style>
