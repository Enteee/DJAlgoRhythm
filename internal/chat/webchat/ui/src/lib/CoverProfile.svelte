<script>
  // "Their song is playing": the big screen lays the person who asked for
  // the playing song over its cover: their drawing drawing itself in, then
  // boiling gently, their name in their own mark, and their labels. Someone
  // the screen cannot place (no user ID) gets a skeleton: a grey face and
  // their name.
  import { t } from './i18n.svelte.js';
  import { markBackground } from './mark.js';
  import Avatar from './Avatar.svelte';
  import TagChips from './TagChips.svelte';

  /** @type {{userId: string, name: string, drawing?: object | null, tags?: string[]}} */
  let { userId, name, drawing = null, tags = [] } = $props();
</script>

<div class="cover-profile">
  <Avatar {userId} {name} {drawing} size="min(11vh, 6.5rem)" animate wobble />
  <div class="who">
    <span class="label">{t('screen.theirSong')}</span>
    <span class="name" class:plain={!userId} style:background-image={userId ? markBackground(userId) : null}
      >{name}</span
    >
    <TagChips codes={tags} />
  </div>
</div>

<style>
  .cover-profile {
    position: absolute;
    inset: auto 0 0 0;
    display: flex;
    align-items: flex-end;
    gap: 0.8rem;
    padding: 2.5rem 0.9rem 0.8rem;
    border-radius: 0 0 var(--radius) var(--radius);
    background: linear-gradient(to top, rgb(0 0 0 / 82%), rgb(0 0 0 / 55%) 55%, transparent);
    animation: rise 0.8s ease-out both;
    animation-delay: 1.2s;
  }

  .who {
    display: flex;
    flex-direction: column;
    gap: 0.1rem;
    min-width: 0;
    font-size: 1.15rem;
  }

  .label {
    font-size: 0.7em;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: rgb(255 255 255 / 75%);
  }

  .name {
    font-size: 1.5em;
    font-weight: 800;
    background-clip: text;
    color: transparent;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    /* The track block's text shadow would show through the clipped text. */
    text-shadow: none;
  }

  .name.plain {
    color: #fff;
  }

  @keyframes rise {
    from {
      opacity: 0;
      translate: 0 1rem;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .cover-profile {
      animation: none;
    }
  }
</style>
