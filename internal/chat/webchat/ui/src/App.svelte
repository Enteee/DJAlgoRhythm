<script>
  import DancingWith from './lib/DancingWith.svelte';
  import Composer from './lib/Composer.svelte';
  import LanguagePicker from './lib/LanguagePicker.svelte';
  import EmojiPicker from './lib/EmojiPicker.svelte';
  import InvitePanel from './lib/InvitePanel.svelte';
  import Message from './lib/Message.svelte';
  import PinnedBar from './lib/PinnedBar.svelte';
  import WelcomeCard from './lib/WelcomeCard.svelte';
  import ProfileCard from './lib/ProfileCard.svelte';
  import Avatar from './lib/Avatar.svelte';
  import NowPlaying from './lib/NowPlaying.svelte';
  import { moodKey, moodOf } from './lib/mood.js';
  import PeoplePanel from './lib/PeoplePanel.svelte';
  import DevicesPanel from './lib/DevicesPanel.svelte';
  import VisualsPanel from './lib/VisualsPanel.svelte';
  import SettingsPanel from './lib/SettingsPanel.svelte';
  import MoodPanel from './lib/MoodPanel.svelte';
  import QueuePanel from './lib/QueuePanel.svelte';
  import SpotifyBanner from './lib/SpotifyBanner.svelte';
  import { room } from './lib/room.svelte.js';
  import { holdOffTop } from './lib/holdtop.js';
  import { i18n, t } from './lib/i18n.svelte.js';
  import { fade } from 'svelte/transition';

  // No pull-to-refresh in Android's captive portal sheet (lib/holdtop.js).
  $effect(() => holdOffTop());

  /** How close to the bottom still counts as "following the conversation". */
  const BOTTOM_SLOP_PX = 48;
  /** Breathing room between the emoji picker and the button or screen edge. */
  const PICKER_GAP_PX = 8;
  /** Failed connection attempts before the loading screen explains itself. */
  const RETRY_HINT_AFTER = 3;

  let invitesOpen = $state(false);
  let queueOpen = $state(false);
  let peopleOpen = $state(false);
  let devicesOpen = $state(false);
  let visualsOpen = $state(false);
  let settingsOpen = $state(false);
  let moodOpen = $state(false);
  /** @type {HTMLElement | undefined} */
  let log = $state();

  let atBottom = $state(true);
  let seenCount = $state(0);

  /**
   * The open emoji picker: which message it reacts to, and the button it hangs
   * off. Owned here rather than inside Message, because in the chat log the
   * log's own overflow clips it and its stacking context traps it behind the
   * side panels.
   *
   * @type {{messageId: string, anchor: HTMLElement} | null}
   */
  let picker = $state(null);
  /** @type {HTMLElement | undefined} */
  let pickerEl = $state();
  /** @type {{top: number, left: number} | null} */
  let pickerAt = $state(null);

  const unread = $derived(Math.max(0, room.messages.length - seenCount));

  // Whether to follow the next render, captured *before* the DOM updates.
  // Measuring afterwards would include the incoming message's own height, so a
  // tall message looks like the reader had scrolled away and following stops.
  let follow = true;

  room.connect();

  $effect.pre(() => {
    void room.messages.length;

    follow = atBottom;
  });

  $effect(() => {
    void room.messages.length;

    if (follow) {
      // Instant, not smooth: an animation would be interrupted by the next
      // message in a busy room, and never reach the bottom.
      jumpToBottom();
    }
  });

  // Sending always returns you to the bottom and resumes following, whether it
  // came from the composer or a message's inline reply box.
  $effect(() => {
    void room.sentCount;

    jumpToBottom();
  });

  /** Recomputes whether the reader is at the bottom. Bound to the log's scroll. */
  function syncScrollState() {
    if (!log) return;

    atBottom = log.scrollHeight - log.scrollTop - log.clientHeight <= BOTTOM_SLOP_PX;

    if (atBottom) {
      seenCount = room.messages.length;
    }
  }

  function jumpToBottom() {
    if (!log) return;

    log.scrollTop = log.scrollHeight;
    atBottom = true;
    seenCount = room.messages.length;
  }

  /** Opens the picker for a message, or closes it when it is already that one. */
  function togglePicker(messageID, anchor) {
    picker = picker?.messageId === messageID ? null : { messageId: messageID, anchor };
    pickerAt = null;
  }

  /**
   * Puts the picker above its button, or below when there is no room, and pulls
   * it back inside the viewport. The reaction buttons sit at the right edge of a
   * message, so a left-anchored panel would hang off the screen.
   */
  function placePicker() {
    if (!picker || !pickerEl) return;

    const anchor = picker.anchor.getBoundingClientRect();
    const box = pickerEl.getBoundingClientRect();

    let top = anchor.top - box.height - PICKER_GAP_PX;
    if (top < PICKER_GAP_PX) {
      top = anchor.bottom + PICKER_GAP_PX;
    }

    const rightmost = window.innerWidth - box.width - PICKER_GAP_PX;
    const left = Math.max(PICKER_GAP_PX, Math.min(anchor.right - box.width, rightmost));

    pickerAt = { top, left };
  }

  // Fixed coordinates go stale as soon as the log scrolls or the window
  // changes, so follow the button rather than leaving the picker behind.
  $effect(() => {
    if (!picker || !pickerEl) return;

    placePicker();

    window.addEventListener('resize', placePicker);
    log?.addEventListener('scroll', placePicker);

    return () => {
      window.removeEventListener('resize', placePicker);
      log?.removeEventListener('scroll', placePicker);
    };
  });

  // A click anywhere else dismisses it, the way the reply box and the drawers
  // already behave.
  $effect(() => {
    if (!picker) return;

    function onPointerDown(event) {
      if (pickerEl?.contains(event.target) || picker?.anchor.contains(event.target)) return;

      picker = null;
    }

    window.addEventListener('pointerdown', onPointerDown);

    return () => window.removeEventListener('pointerdown', onPointerDown);
  });

  function closePanels() {
    queueOpen = false;
    invitesOpen = false;
    peopleOpen = false;
    devicesOpen = false;
    visualsOpen = false;
    settingsOpen = false;
    moodOpen = false;
  }

  // Both panels sit beside the chat on a wide screen, so both can be open. On a
  // phone they are drawers over the same space, so opening one closes the other
  // rather than stacking them.
  const narrow = typeof window !== 'undefined' ? window.matchMedia('(max-width: 48rem)') : null;

  function toggleQueue() {
    queueOpen = !queueOpen;

    if (queueOpen && narrow?.matches) {
      invitesOpen = false;
      peopleOpen = false;
      devicesOpen = false;
      visualsOpen = false;
      settingsOpen = false;
      moodOpen = false;
    }
  }

  // People, invites and devices share the right-hand column, so they replace
  // each other on any screen.
  function toggleInvites() {
    invitesOpen = !invitesOpen;

    if (invitesOpen) {
      peopleOpen = false;
      devicesOpen = false;
      visualsOpen = false;
      settingsOpen = false;
      moodOpen = false;
      if (narrow?.matches) queueOpen = false;
    }
  }

  function togglePeople() {
    peopleOpen = !peopleOpen;

    if (peopleOpen) {
      invitesOpen = false;
      devicesOpen = false;
      visualsOpen = false;
      settingsOpen = false;
      moodOpen = false;
      if (narrow?.matches) queueOpen = false;
    }
  }

  function toggleDevices() {
    devicesOpen = !devicesOpen;

    if (devicesOpen) {
      invitesOpen = false;
      peopleOpen = false;
      visualsOpen = false;
      settingsOpen = false;
      moodOpen = false;
      if (narrow?.matches) queueOpen = false;
    }
  }

  function toggleVisuals() {
    visualsOpen = !visualsOpen;

    if (visualsOpen) {
      invitesOpen = false;
      peopleOpen = false;
      devicesOpen = false;
      settingsOpen = false;
      moodOpen = false;
      if (narrow?.matches) queueOpen = false;
    }
  }

  // The room's mood, as its emoji in the bar; its name on hover.
  const mood = $derived(moodOf(room.settings?.mood));
  const moodLabel = $derived(t('bar.mood', { mood: t(moodKey(mood.code)) }));

  function toggleSettings() {
    settingsOpen = !settingsOpen;

    if (settingsOpen) {
      invitesOpen = false;
      peopleOpen = false;
      devicesOpen = false;
      visualsOpen = false;
      moodOpen = false;
      if (narrow?.matches) queueOpen = false;
    }
  }

  // The mood and what the room keeps out, opened from the mood's emoji.
  function toggleMood() {
    moodOpen = !moodOpen;

    if (moodOpen) {
      invitesOpen = false;
      peopleOpen = false;
      devicesOpen = false;
      visualsOpen = false;
      settingsOpen = false;
      if (narrow?.matches) queueOpen = false;
    }
  }

  // Losing admin (or the feature) closes the panel rather than leaving it
  // showing a list that can no longer be refreshed.
  $effect(() => {
    if (!room.isAdmin || !room.deviceControl) devicesOpen = false;
  });
  $effect(() => {
    if (!room.isAdmin) visualsOpen = false;
  });
  $effect(() => {
    if (!room.isAdmin) settingsOpen = false;
  });
  $effect(() => {
    if (!room.isAdmin) moodOpen = false;
  });

  /**
   * Whether the Fullscreen API is usable at all.
   *
   * Checked rather than assumed: iPhone Safari exposes fullscreen only on
   * <video>, and a lot of this room's guests arrive by scanning a QR code with
   * exactly that browser. Offering a button that silently does nothing is worse
   * than not offering one.
   */
  const canFullscreen =
    typeof document !== 'undefined' && !!document.documentElement.requestFullscreen;

  let fullscreen = $state(false);

  // Tracks the real state rather than our last click: Escape and the browser's
  // own chrome both leave fullscreen without telling us.
  $effect(() => {
    if (!canFullscreen) return;

    const sync = () => (fullscreen = !!document.fullscreenElement);

    document.addEventListener('fullscreenchange', sync);
    sync();

    return () => document.removeEventListener('fullscreenchange', sync);
  });

  // Both literals appear here rather than behind a ternary inside t(), so the
  // catalog checker can see them used. $derived, not a plain const: t() reads
  // the current language, and a bare const would freeze at the startup one.
  const fullscreenLabel = $derived(
    fullscreen ? t('bar.exitFullscreen') : t('bar.fullscreen'),
  );

  async function toggleFullscreen() {
    try {
      if (document.fullscreenElement) {
        await document.exitFullscreen();
      } else {
        await document.documentElement.requestFullscreen();
      }
    } catch {
      // Refused, usually because the gesture was not trusted. The button state
      // follows fullscreenchange, so nothing is left looking wrong.
    }
  }

  // Escape closes the panels from anywhere, which matters most for the
  // narrow-screen drawers where the scrim is the only other way out.
  $effect(() => {
    function onKey(event) {
      if (event.key === 'Escape') {
        invitesOpen = false;
        queueOpen = false;
        peopleOpen = false;
        devicesOpen = false;
        visualsOpen = false;
        settingsOpen = false;
        moodOpen = false;
        picker = null;
      }
    }

    window.addEventListener('keydown', onKey);

    return () => window.removeEventListener('keydown', onKey);
  });

  const artPath = $derived(room.nowPlaying?.artPath ?? '');

  // Honour the reduced-motion preference by collapsing the crossfade rather
  // than suppressing the artwork itself.
  const crossfadeMs =
    typeof window !== 'undefined' &&
    window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
      ? 0
      : 600;

  // $derived.by so that reading i18n.lang through t() re-runs this on a
  // language change. A plain function would compile and then stay frozen.
  const typingLabel = $derived.by(() => {
    const names = room.typingNames;
    if (names.length === 0) return '';
    if (names.length > 2) return t('chat.typingSeveral');

    // i18n.list joins with the language's own conjunction: "A und B", "A et B".
    return t('chat.typing', { count: names.length, names: i18n.list(names) });
  });

  // Screen readers, spellcheck and hyphenation all read this, and the static
  // shell in index.html can only ever carry one hardcoded value.
  $effect(() => {
    document.documentElement.lang = i18n.tag;
  });
</script>

<header class="bar">
  <strong>DJAlgoRhythm</strong>

  {#if !room.connected}
    <span class="status offline">{t('bar.reconnecting')}</span>
  {/if}

  {#if room.isAdmin}
    <!-- Admins change it in the Mood panel, so the emoji opens it. -->
    <button
      type="button"
      class="chip mood"
      class:active={moodOpen}
      aria-expanded={moodOpen}
      aria-label={moodLabel}
      title={moodLabel}
      onclick={toggleMood}
    >
      {mood.emoji}
    </button>
  {:else}
    <span class="chip mood" role="img" aria-label={moodLabel} title={moodLabel}>{mood.emoji}</span>
  {/if}

  <NowPlaying />

  <button
    type="button"
    class="present"
    class:active={peopleOpen}
    aria-expanded={peopleOpen}
    title={t('people.open')}
    onclick={togglePeople}
  >
    {t('bar.online', { count: room.presence.filter((user) => !user.away).length })}
  </button>

  {#if room.unreadPrivate.length > 0}
    <!-- Private messages stay where they were posted; this finds them. -->
    <button
      type="button"
      class="chip private-unread"
      title={t('private.unreadHint', { count: room.unreadPrivate.length })}
      onclick={() => room.showUnreadPrivate()}
    >
      {t('bar.privateUnread', { count: room.unreadPrivate.length })}
    </button>
  {/if}

  <div class="spacer"></div>

  {#if room.canInteract}
    <button
      type="button"
      class="chip help"
      aria-label={t('bar.help')}
      title={t('bar.help')}
      onclick={() => room.showWelcome()}>?</button
    >
  {/if}

  <LanguagePicker />

  <!-- You: your face and your name. Opens your profile: name, drawing and
       labels. -->
  {#if room.canInteract}
    <button
      type="button"
      class="chip me"
      title={t('profile.edit')}
      disabled={!room.self?.named}
      onclick={() => (room.profileOpen = true)}
    >
      {#if room.self?.named}
        <Avatar userId={room.self.id} name={room.self.name} drawing={room.drawings[room.self.id]} size="1.3rem" />
      {/if}
      <span class:name={!!room.self}>{room.self?.name ?? t('bar.namePending')}</span>
      {#if room.isAdmin}<span class="admin">{t('bar.adminBadge')}</span>{/if}
    </button>
  {/if}

  <button
    type="button"
    class="chip"
    class:active={queueOpen}
    aria-expanded={queueOpen}
    onclick={toggleQueue}
  >
    {t('bar.queue')}
    {#if room.queue.length > 0}<span class="count">{room.queue.length}</span>{/if}
  </button>

  <button
    type="button"
    class="chip"
    class:active={invitesOpen}
    aria-expanded={invitesOpen}
    onclick={toggleInvites}
  >
    {t('bar.invite')}
  </button>

  {#if room.isAdmin && room.deviceControl}
    <button
      type="button"
      class="chip"
      class:active={devicesOpen}
      aria-expanded={devicesOpen}
      onclick={toggleDevices}
    >
      {t('bar.devices')}
    </button>
  {/if}

  {#if room.isAdmin}
    <button
      type="button"
      class="chip"
      class:active={visualsOpen}
      aria-expanded={visualsOpen}
      onclick={toggleVisuals}
    >
      {t('bar.visuals')}
    </button>
    <button
      type="button"
      class="chip"
      class:active={settingsOpen}
      aria-expanded={settingsOpen}
      onclick={toggleSettings}
    >
      {t('bar.settings')}
    </button>
  {/if}

  {#if canFullscreen}
    <button
      type="button"
      class="chip fullscreen"
      class:active={fullscreen}
      aria-pressed={fullscreen}
      title={fullscreenLabel}
      aria-label={fullscreenLabel}
      onclick={toggleFullscreen}
    >
      {fullscreen ? '⤡' : '⤢'}
    </button>
  {/if}
</header>

<SpotifyBanner />

{#if room.notice}
  <!-- Translated at render time rather than when it arrived, so a notice on
       screen stays correct through a language switch. -->
  <p class="notice" role="status">{t(room.notice.code, room.notice.vars)}</p>
{/if}

<!-- Row on wide screens so the chat and the panels are usable at once: the queue
     on the left, the invites on the right. On narrow screens both become bottom
     drawers, because a 21rem column leaves no room for the conversation. -->
<div class="body">
  {#if queueOpen}
    <aside class="side queue">
      <QueuePanel onclose={() => (queueOpen = false)} />
    </aside>
  {/if}

  <div class="chat">
    <!-- What an admin pinned stays here, above the log, while the chat
         scrolls under it; a tap finds it where it was said. -->
    {#if room.pinned.length > 0}
      <div class="pins">
        <PinnedBar pins={room.pinned} onselect={(id) => room.jumpTo(id)} />
      </div>
    {/if}

    <!-- The artwork is scoped to the message log, so the typing line and the
         composer keep the app's own chrome rather than sitting on the cover. -->
    <div class="log">
      {#if artPath}
        <!-- Keyed so each cover gets its own element and the two crossfade.
             background-image itself is not animatable. -->
        {#key artPath}
          <div
            class="artwork"
            aria-hidden="true"
            style:background-image={`url("${artPath}")`}
            in:fade={{ duration: crossfadeMs }}
            out:fade={{ duration: crossfadeMs }}
          ></div>
        {/key}
      {/if}

      <main bind:this={log} onscroll={syncScrollState}>
        {#if room.messages.length === 0}
          <p class="empty">{t('chat.empty')}</p>
        {/if}

        {#each room.messages as message (message.id)}
          <Message
            {message}
            readonly={!room.canInteract}
            pickerOpen={picker?.messageId === message.id}
            onpicker={togglePicker}
          />
        {/each}
      </main>

      {#if !atBottom}
        <button
          type="button"
          class="jump"
          onclick={jumpToBottom}
          aria-label={unread > 0 ? t('chat.jumpUnread', { count: unread }) : t('chat.jumpLatest')}
        >
          <span class="arrow" aria-hidden="true">↓</span>
          {#if unread > 0}
            <span class="badge">{unread > 99 ? t('chat.unreadOverflow') : unread}</span>
          {/if}
        </button>
      {/if}
    </div>

    {#if room.privateBanner > 0 && room.unreadPrivate.length > 0}
      <div class="private-banner" role="status">
        <span>{t('private.whileAway', { count: room.unreadPrivate.length })}</span>
        <button type="button" class="show" onclick={() => room.showUnreadPrivate()}>
          {t('private.show')}
        </button>
        <button
          type="button"
          class="dismiss"
          aria-label={t('private.dismiss')}
          onclick={() => room.dismissPrivateBanner()}>✕</button
        >
      </div>
    {/if}

    {#if room.canInteract}
      <p class="typing" aria-live="polite">{typingLabel}</p>

      <DancingWith />
      <Composer />
    {:else}
      <!-- The social playlist is off: the DJ plays on its own and only admins
           chat. Guests read along; this stands where they would write. -->
      <p class="social-off" role="status">{t('chat.socialOff')}</p>
    {/if}
  </div>

  {#if invitesOpen}
    <aside class="side invites">
      <InvitePanel onclose={() => (invitesOpen = false)} />
    </aside>
  {/if}

  {#if peopleOpen}
    <aside class="side invites">
      <PeoplePanel onclose={() => (peopleOpen = false)} />
    </aside>
  {/if}

  {#if devicesOpen}
    <aside class="side invites">
      <DevicesPanel onclose={() => (devicesOpen = false)} />
    </aside>
  {/if}

  {#if visualsOpen}
    <aside class="side invites">
      <VisualsPanel onclose={() => (visualsOpen = false)} />
    </aside>
  {/if}

  {#if settingsOpen}
    <aside class="side invites">
      <SettingsPanel onclose={() => (settingsOpen = false)} />
    </aside>
  {/if}

  {#if moodOpen}
    <aside class="side invites">
      <MoodPanel onclose={() => (moodOpen = false)} />
    </aside>
  {/if}

  {#if queueOpen || invitesOpen || peopleOpen || devicesOpen || visualsOpen || settingsOpen || moodOpen}
    <!-- Only rendered as a dimming layer in the drawer layout; see the media
         query. Shared by both panels, so tapping away closes whichever is open. -->
    <div
      class="scrim"
      role="button"
      tabindex="-1"
      aria-label={t('chat.closePanel')}
      onclick={closePanels}
      onkeydown={(event) => event.key === 'Escape' && closePanels()}
    ></div>
  {/if}
</div>

<!-- Deliberately outside .body: in there the chat log's overflow clips the
     picker and its stacking context paints it under the side panels. -->
{#if picker}
  <div
    class="picker-layer"
    style:top={`${pickerAt?.top ?? 0}px`}
    style:left={`${pickerAt?.left ?? 0}px`}
    style:visibility={pickerAt ? 'visible' : 'hidden'}
    bind:this={pickerEl}
  >
    <EmojiPicker
      onpick={(emoji) => room.react(picker.messageId, emoji)}
      onclose={() => (picker = null)}
    />
  </div>
{/if}

<!-- Asked once per session, as soon as the room reports an unchosen name. -->
{#if !room.canInteract}
  <!-- Reading along needs no name, and the welcome explains requesting. -->
{:else if room.self && !room.self.named}
  <!-- Joining is this card: the name (required), a drawing and labels. -->
  <ProfileCard first />
{:else if room.profileOpen && room.self?.named}
  <ProfileCard />
{:else if room.welcome && room.self?.named}
  <!-- After the name, never before it: name, then how it works, then the chat. -->
  <WelcomeCard />
{/if}

<!-- Shown until the first hello arrives, not whenever the socket is down: a
     reconnect mid-party is a blip the bar reports, and blanking the whole room
     back to a loading screen over it would be worse than the blip. -->
{#if !room.ready}
  <div class="loading" role="status" aria-live="polite">
    <span class="spinner" aria-hidden="true"></span>
    <p>{t('loading.connecting')}</p>
    {#if room.attempts >= RETRY_HINT_AFTER}
      <!-- The invite tokens are minted fresh each run, so a link from before a
           restart will retry for ever behind a spinner saying nothing. -->
      <p class="hint">{t('loading.stillTrying')}</p>
    {/if}
  </div>
{/if}

<style>
  /* Covers everything: until the first hello there is no room to look at,
     and a half-drawn shell reads as broken rather than loading. */
  .loading {
    position: fixed;
    inset: 0;
    z-index: 50;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 0.9rem;
    padding: 2rem;
    text-align: center;
    background: var(--bg);
    color: var(--dim);
  }

  .loading p {
    margin: 0;
  }

  .loading .hint {
    max-width: 22rem;
    font-size: 0.85em;
    opacity: 0.8;
  }

  .spinner {
    width: 2rem;
    height: 2rem;
    border: 2px solid var(--line);
    border-top-color: var(--accent);
    border-radius: 50%;
    animation: spin 0.9s linear infinite;
  }

  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }

  /* A spinner is motion for its own sake; anyone who has asked for less of it
     still gets the text, which is the part that carries the meaning. */
  @media (prefers-reduced-motion: reduce) {
    .spinner {
      animation: none;
      border-top-color: var(--line);
      opacity: 0.6;
    }
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.55rem 0.75rem;
    padding-top: max(0.55rem, env(safe-area-inset-top));
    border-bottom: 1px solid var(--line);
    background: var(--panel);
    flex-wrap: wrap;
  }

  .bar strong {
    color: var(--accent);
  }

  .spacer {
    flex: 1;
  }

  /* Reads as the plain "N online" it always was; it opens the people list. */
  .present {
    font-size: 0.8em;
    color: var(--dim);
    background: transparent;
    border: 0;
    padding: 0.2rem 0.3rem;
    border-radius: 0.4rem;
    text-decoration: underline dotted;
    text-underline-offset: 0.2em;
    cursor: pointer;
  }

  .present:hover,
  .present.active {
    color: var(--accent);
  }

  .status.offline {
    font-size: 0.8em;
    color: #f0d9a8;
  }

  .chip {
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 0.2rem 0.65rem;
    font-size: 0.85em;
    display: inline-flex;
    gap: 0.35rem;
    align-items: center;
  }

  .chip.me {
    padding-inline: 0.3rem 0.55rem;
  }

  .chip.mood {
    padding-inline: 0.45rem;
    flex: none;
  }

  .help {
    font-weight: 700;
    padding-inline: 0.55rem;
  }

  .chip.me .name {
    font-weight: 700;
  }

  .chip.active {
    border-color: var(--accent);
    color: var(--accent);
  }

  .admin {
    background: var(--accent);
    color: var(--accent-ink);
    border-radius: 999px;
    padding: 0 0.35rem;
    font-size: 0.85em;
    font-weight: 600;
  }

  .chip.private-unread {
    border-color: var(--private);
    color: var(--private);
    font-weight: 600;
  }

  .private-banner {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    margin: 0.35rem 0.75rem 0;
    padding: 0.4rem 0.65rem;
    border: 1px dashed var(--private);
    border-radius: var(--radius);
    background: var(--private-bg);
    color: var(--private);
    font-size: 0.85em;
  }

  .private-banner span {
    flex: 1;
  }

  .private-banner .show {
    background: var(--private);
    color: #1a1326;
    border: 0;
    border-radius: 999px;
    padding: 0.2rem 0.75rem;
    font-weight: 600;
  }

  .private-banner .dismiss {
    background: transparent;
    border: 0;
    color: var(--dim);
  }

  .notice {
    margin: 0;
    padding: 0.4rem 0.75rem;
    background: #3a2c12;
    color: #f0d9a8;
    font-size: 0.83em;
  }

  .body {
    display: flex;
    flex: 1;
    /* Without this the flex children refuse to shrink and the chat log stops
       scrolling, pushing the composer off-screen. */
    min-height: 0;
  }

  .chat {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-width: 0;
    min-height: 0;
    position: relative;
    /* Keeps the blurred artwork from bleeding past the chat column. */
    overflow: hidden;
  }

  /* Three pins at most, and never more than a third of the column: the
     chat has to stay usable below them. */
  .pins {
    flex: none;
    max-height: 33%;
    overflow-y: auto;
    padding: 0.5rem 0.75rem 0.25rem;
    border-bottom: 1px solid var(--line);
  }

  /* Holds the artwork and the scrolling messages, and nothing else. Clipping
     here is what keeps the cover out of the composer. */
  .log {
    position: relative;
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    overflow: hidden;
  }

  .artwork {
    position: absolute;
    inset: 0;
    background-position: center;
    background-size: cover;
    /* Softened and dimmed so a cover sits behind the conversation rather than
       competing with it, while still being recognisable as the album.
       See --artwork-blur in app.css to tune. */
    filter: blur(var(--artwork-blur)) brightness(0.4) saturate(1.15);
    /* The blur samples past the edges, leaving them pale; scaling up hides it. */
    transform: scale(1.08);
    will-change: opacity;
  }

  .jump {
    position: absolute;
    right: 1rem;
    bottom: 1rem;
    z-index: 4;
    display: flex;
    align-items: center;
    gap: 0.3rem;
    background: var(--panel-raised);
    color: var(--fg);
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 0.4rem 0.55rem;
    box-shadow: 0 0.25rem 0.75rem rgb(0 0 0 / 45%);
  }

  .jump:hover {
    border-color: var(--accent);
  }

  .jump .arrow {
    font-size: 1rem;
    line-height: 1;
  }

  .jump .badge {
    background: var(--accent);
    color: var(--accent-ink);
    border-radius: 999px;
    padding: 0 0.35rem;
    font-size: 0.75em;
    font-weight: 700;
  }

  /* Wide screens: a real column beside the chat, which keeps both visible
     instead of floating over the conversation. */
  .side {
    flex: 0 0 21rem;
    width: 21rem;
    display: flex;
    flex-direction: column;
    min-height: 0;
    background: var(--panel);
  }

  .side.queue {
    border-right: 1px solid var(--line);
  }

  .side.invites {
    border-left: 1px solid var(--line);
  }

  .count {
    background: var(--panel);
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 0 0.3rem;
    font-size: 0.85em;
    font-variant-numeric: tabular-nums;
  }

  .scrim {
    display: none;
  }

  /* Between the drawers (11) and the name prompt (20): the picker is opened
     from the chat while a side panel may be open beside it, but it must never
     cover the dialog that is waiting for a name. */
  .picker-layer {
    position: fixed;
    z-index: 15;
  }

  main {
    /* Lifted above the artwork: a positioned sibling paints over static
       elements regardless of document order. */
    position: relative;
    z-index: 1;
    flex: 1;
    overflow-y: auto;
    padding: 0.75rem;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    /* No scroll-behavior: smooth here. It would animate the programmatic jump
       to the bottom, which then gets interrupted by the next message. */
  }

  .empty {
    color: var(--dim);
    font-size: 0.9em;
    text-align: center;
    margin: auto;
    max-width: 24rem;
  }

  .social-off {
    margin: 0;
    padding: 0.75rem;
    border-top: 1px solid var(--line);
    color: var(--dim);
    text-align: center;
    font-size: 0.9em;
  }

  .typing {
    margin: 0;
    min-height: 1.15em;
    padding: 0 0.75rem;
    font-size: 0.8em;
    color: var(--dim);
  }

  /* Narrow screens: the panels become bottom drawers over the chat, because a
     21rem column leaves no room for the conversation. */
  @media (max-width: 48rem) {
    .scrim {
      display: block;
      position: fixed;
      inset: 0;
      background: rgb(0 0 0 / 55%);
      border: 0;
      z-index: 10;
    }

    .side {
      position: fixed;
      left: 0;
      right: 0;
      bottom: 0;
      width: auto;
      flex: none;
      z-index: 11;
      max-height: 85dvh;
      border-top: 1px solid var(--line);
      border-radius: var(--radius) var(--radius) 0 0;
      padding-bottom: env(safe-area-inset-bottom);
      box-shadow: 0 -0.5rem 2rem rgb(0 0 0 / 45%);
    }

    .side.queue,
    .side.invites {
      border-left: 0;
      border-right: 0;
    }
  }
</style>
