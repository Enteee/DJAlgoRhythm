<script>
  // Someone's emoji labels. Compact by default (the emoji, with the words as
  // a tooltip and for screen readers); words shows them written out, for a
  // profile. Labels this build does not know are left out.
  import { t } from './i18n.svelte.js';
  import { known, SPEAK } from './tags.js';

  let { codes = [], words = false } = $props();

  const tags = $derived(known(codes));
</script>

{#if tags.length > 0}
  <span class="tags" class:words>
    {#each tags as tag (tag.code)}
      {@const spelled = words && tag.group !== SPEAK}
      <span class="tag" title={t(`tag.${tag.code}`)} aria-label={spelled ? undefined : t(`tag.${tag.code}`)}>
        <span aria-hidden={spelled ? 'true' : undefined}>{tag.emoji}</span>
        {#if words && tag.group !== SPEAK}<span class="word">{t(`tag.${tag.code}`)}</span>{/if}
      </span>
    {/each}
  </span>
{/if}

<style>
  .tags {
    display: inline-flex;
    flex-wrap: wrap;
    gap: 0.15em;
    align-items: center;
  }

  .tags.words {
    gap: 0.35rem;
  }

  .words .tag {
    display: inline-flex;
    gap: 0.3em;
    align-items: center;
    background: var(--panel-raised, rgb(255 255 255 / 8%));
    border: 1px solid var(--line, rgb(255 255 255 / 15%));
    border-radius: 999px;
    padding: 0.1rem 0.55rem;
    font-size: 0.85em;
  }
</style>
