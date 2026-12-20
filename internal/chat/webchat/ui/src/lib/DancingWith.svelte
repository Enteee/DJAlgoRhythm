<script>
  // Above the composer: who you dance with, the people the big screen joins
  // you to with a line. Tapping one writes to them privately, so a line on
  // the wall can turn into a conversation. Each chip wears the person's
  // labels as on the big screen: pronouns before the name, the rest after.
  import { dancing } from './dancing.svelte.js';
  import { pronounOf } from './tags.js';
  import TagChips from './TagChips.svelte';
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';
</script>

{#snippet who(user)}
  {@const pronoun = pronounOf(user.tags ?? [])}
  {#if pronoun}<span class="pronoun" title={t(`tag.${pronoun.code}`)}>{pronoun.emoji}</span>{/if}
  <span>{user.name}</span>
  <TagChips codes={(user.tags ?? []).filter((code) => code !== pronoun?.code)} />
{/snippet}

{#if dancing.people.length > 0}
  <div class="dancing">
    <span class="label"><span aria-hidden="true">💃</span> {t('dancing.with')}</span>
    <ul>
      {#each dancing.people as user (user.id)}
        <li>
          {#if room.canMessage(user.id)}
            <button
              type="button"
              class:active={room.privateTo?.id === user.id}
              class:away={user.away}
              aria-label={t('dancing.write', { name: user.name })}
              title={t('dancing.write', { name: user.name })}
              onclick={() => room.startPrivate(user)}>{@render who(user)}</button
            >
          {:else}
            <span class="chip" class:away={user.away}>{@render who(user)}</span>
          {/if}
        </li>
      {/each}
    </ul>
  </div>
{/if}

<style>
  .dancing {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.3rem 0.75rem 0;
    font-size: 0.85rem;
    overflow-x: auto;
    scrollbar-width: none;
  }

  .label {
    flex: none;
    color: var(--dim);
    white-space: nowrap;
  }

  ul {
    display: flex;
    gap: 0.35rem;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  button,
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 0.25em;
    white-space: nowrap;
    padding: 0.15rem 0.6rem;
    border-radius: 999px;
    border: 1px solid var(--line);
    background: var(--panel-raised);
    color: inherit;
    font: inherit;
  }

  button {
    cursor: pointer;
  }

  button.active {
    border-color: var(--accent);
    color: var(--accent);
  }

  .away {
    opacity: 0.55;
  }
</style>
