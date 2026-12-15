<script>
  // Says so while the bot is not logged into Spotify. Administrators get the
  // button that starts the login; the server sends the consent URL to nobody
  // else, so guests only learn why their requests are waiting.
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';
</script>

{#if !room.spotify.connected}
  <p class="spotify" role="status">
    {#if room.spotify.loginUrl}
      <span>{t('spotify.adminPrompt')}</span>
      <!-- Same tab: Spotify redirects back to the callback, which returns here. -->
      <a class="connect" href={room.spotify.loginUrl}>{t('spotify.connect')}</a>
    {:else}
      <span>{t('spotify.guestWaiting')}</span>
    {/if}
  </p>
{/if}

<style>
  .spotify {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem 0.75rem;
    margin: 0;
    padding: 0.5rem 0.75rem;
    background: #12351f;
    color: #c9f2d6;
    font-size: 0.9em;
  }

  .connect {
    padding: 0.3rem 0.8rem;
    border-radius: 999px;
    background: #1db954;
    color: #04130a;
    font-weight: 600;
    text-decoration: none;
  }

  .connect:focus-visible {
    outline: 2px solid #c9f2d6;
    outline-offset: 2px;
  }
</style>
