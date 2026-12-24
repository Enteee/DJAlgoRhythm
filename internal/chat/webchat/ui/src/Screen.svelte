<script>
  // The big-screen view at /chat/screen, meant for a beamer or a TV at the
  // party. It is the same room as /chat, made of the same components, but
  // nothing on it is interactive: what is playing, what is next, the chat as
  // it happens, who is here, and the QR code that gets a phone into it: the
  // WiFi's when there is one, since its captive portal opens the chat,
  // otherwise the chat's own. Behind all of it, in front of the visuals, the
  // taste constellation spans the whole screen.
  import Constellation from './lib/Constellation.svelte';
  import PeopleBadges from './lib/PeopleBadges.svelte';
  import CoverProfile from './lib/CoverProfile.svelte';
  import { requesterOf } from './lib/taste.js';
  import LyricsBar from './lib/LyricsBar.svelte';
  import Message from './lib/Message.svelte';
  import PinnedBar from './lib/PinnedBar.svelte';
  import ProgressBar from './lib/ProgressBar.svelte';
  import QueuePanel from './lib/QueuePanel.svelte';
  import Qr from './lib/Qr.svelte';
  import SpotifyBanner from './lib/SpotifyBanner.svelte';
  import Background from './lib/visuals/Background.svelte';
  import { FALLBACK_PALETTE, loadCover } from './lib/visuals/palette.js';
  import { AudioLevels } from './lib/visuals/audio.js';
  import { chooseLook, LOOK_NAMES } from './lib/visuals/looks.js';
  import { moodKey, moodOf } from './lib/mood.js';
  import { clock, guessing, places, revealed, secondsUntil } from './lib/quiz.js';
  import { room } from './lib/room.svelte.js';
  import { i18n, t } from './lib/i18n.svelte.js';
  import { typedAddress, wifiPayload } from './lib/wifi.js';
  import { fade, fly } from 'svelte/transition';
  import { flip } from 'svelte/animate';

  /** Only the tail of the conversation fits on a wall; older ones scroll off. */
  const FEED_LENGTH = 40;
  /**
   * How long a message stays on the wall. Nobody reads old chat off a beamer,
   * and a quiet room should leave the middle to the constellation behind it.
   * Phones keep the whole history.
   */
  const FEED_SHOW_MS = 60_000;
  const FEED_FADE_MS = 800;
  /** A new message rises into place this fast, and the others glide up for it. */
  const FEED_ARRIVE_MS = 400;
  /** How far, in px, a new message rises as it fades in. */
  const FEED_RISE_PX = 16;
  // With reduced motion, messages simply appear and go, as the rest of the
  // wall does.
  const feedMotion =
    typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 1;
  const ADMIN_ROLES = new Set(['owner', 'admin']);
  const CROSSFADE_MS = 600;

  /** @type {HTMLElement | undefined} */
  let feed = $state();

  const track = $derived(room.nowPlaying);
  // Private messages are addressed to this browser's session, which on a
  // screen everyone can read would be the wrong audience. What an admin
  // pinned stays above the feed instead of passing through it.
  const publicMessages = $derived(room.messages.filter((m) => !m.private && !m.pinnedAt));
  const pins = $derived(room.pinned.filter((m) => !m.private));
  let now = $state(Date.now());
  // By the server's clock, which on the appliance is this box's: a reload
  // does not bring back what has already had its minute.
  const messages = $derived(publicMessages.filter((m) => now - m.ts < FEED_SHOW_MS).slice(-FEED_LENGTH));
  // Woken when the oldest message on the wall has had its minute, not every
  // second: each new list made the feed measure all its messages to animate.
  $effect(() => {
    if (!messages.length) return undefined;
    const oldest = Math.min(...messages.map((m) => m.ts));
    const timer = setTimeout(() => (now = Date.now()), Math.max(50, oldest + FEED_SHOW_MS - Date.now()));
    return () => clearTimeout(timer);
  });
  // Read-only: promoting happens in the chat, never on the wall.
  const people = $derived(
    [...room.presence].sort((a, b) => {
      const byRole = Number(ADMIN_ROLES.has(b.role)) - Number(ADMIN_ROLES.has(a.role));
      return byRole || a.name.localeCompare(b.name);
    }),
  );
  const wifiText = $derived(room.wifi?.ssid ? wifiPayload(room.wifi) : '');
  // With the social playlist off the DJ plays on its own: the wall shows the
  // music alone, without the chat, the codes to join it, the graph or the
  // people, in one column in the middle.
  const social = $derived(room.settings?.socialPlaylist !== false);
  // Where the chat is, for whoever closed the sign-in sheet or never saw one:
  // typed into a real browser on the WiFi, it opens the chat just the same.
  const chatAddress = $derived(typedAddress(room.invites?.guest));
  // Whose song is playing, if a guest asked for it: their profile goes over
  // the cover, the only place the screen credits them. The ID comes with the
  // track, or else from the taste map; the name from presence, or the track's
  // own if they left. Without an ID the card is a skeleton: the name alone.
  const requesterId = $derived(track?.requesterId || requesterOf(room.taste, track?.trackId ?? ''));
  const requester = $derived.by(() => {
    const person = requesterId ? room.personOf(requesterId) : undefined;
    const name = person?.name ?? track?.requestedBy ?? '';
    return name ? { id: requesterId, name, tags: person?.tags ?? [] } : null;
  });

  // The song quiz: while a round is guessed the server sends no title,
  // artist or cover, and the cover's place shows the riddle and the time
  // left; once revealed, whoever got it goes over the cover instead of the
  // requester, and the night's scores take the queue's place.
  const quizOn = $derived(!!room.quiz?.on);
  const hidden = $derived(guessing(room.quiz));
  const winner = $derived.by(() => {
    if (!revealed(room.quiz) || !room.quiz.winnerId) return null;
    const person = room.personOf(room.quiz.winnerId);
    return { id: room.quiz.winnerId, name: person?.name ?? room.quiz.winnerName, tags: person?.tags ?? [] };
  });
  const leaders = $derived(quizOn ? places(room.quiz.scores, 5) : []);
  let quizNow = $state(Date.now());
  $effect(() => {
    if (!hidden) return;
    quizNow = Date.now();
    const timer = setInterval(() => (quizNow = Date.now()), 1000);
    return () => clearInterval(timer);
  });
  const quizLeft = $derived(hidden ? clock(secondsUntil(room.quiz.guessEndsAtMs, quizNow)) : '');

  // Its language rotates on its own and must not drag the admin chat along,
  // which on the appliance is the same person (see room.connect).
  // A wall, not a guest: it stays out of the "online" list.
  room.connect({ passiveLanguage: true, screen: true });

  // The languages it rotates through are the admins' choice (Settings panel,
  // or --screen-languages to start with); every language until they say.
  $effect(() => {
    i18n.setRotation(room.settings?.screenLanguages);
  });

  // The music itself, where the appliance offers it; a calm stand-in elsewhere.
  // The playing song's cover colours, for the crews in the graph and the
  // people list: the background loads the same cover for its own palette.
  let coverPalette = $state(FALLBACK_PALETTE);
  $effect(() => {
    let stale = false;
    loadCover(track?.artPath ?? '').then(({ palette }) => {
      if (!stale) coverPalette = palette;
    });

    return () => {
      stale = true;
    };
  });

  // Admins can black out the whole wall, or drop only its moving background
  // (Settings panel, or --big-screen and --visuals to start with). Black means
  // nothing at all: no frame loop and no listening either.
  const screenOn = $derived(room.settings?.bigScreen !== false);
  const visualsOn = $derived(room.settings?.visuals !== false);

  const audio = new AudioLevels();
  $effect(() => {
    if (!screenOn) return;
    audio.start();

    return () => audio.stop();
  });

  // One look per song, chosen by the song, so a reload keeps it, unless an
  // admin picked another for it.
  // ?look=<name> pins one (see lib/visuals/looks.js), for trying it out on a
  // beamer; ?look=cycle shows every look in turn, its name in a corner.
  /** How long ?look=cycle shows each look. */
  const CYCLE_LOOK_MS = 20_000;
  const params = new URLSearchParams(location.search);
  const pinnedLook = params.get('look');
  const cycling = pinnedLook === 'cycle';
  let cycleIndex = $state(0);
  $effect(() => {
    if (!cycling) return;

    const timer = setInterval(() => (cycleIndex = (cycleIndex + 1) % LOOK_NAMES.length), CYCLE_LOOK_MS);
    return () => clearInterval(timer);
  });
  // ?demo moves the background as if something were playing, to judge the
  // looks on a beamer without music.
  const demo = params.has('demo');
  // ?lyricsdebug shows how the lyrics' timing check is going.
  const lyricsDebug = params.has('lyricsdebug');

  /** The lyrics bar's height, kept free at the bottom so it covers nothing. */
  let lyricsHeight = $state(0);
  // The room's mood (Settings panel, or --mood to start with) picks the looks
  // a song chooses from and how lively they are.
  const mood = $derived(moodOf(room.settings?.mood));
  // An admin can pick another look for the playing song from the chat.
  const look = $derived(
    chooseLook({ cycling, cycleIndex, pinned: pinnedLook, override: room.look, track, mood: mood.code }),
  );

  // Always follow: there is nobody to scroll back on a wall.
  $effect(() => {
    void messages.length;

    if (feed) {
      feed.scrollTop = feed.scrollHeight;
    }
  });

  $effect(() => {
    document.documentElement.lang = i18n.tag;
  });
</script>

{#if !screenOn}
  <div class="blackout" aria-hidden="true"></div>
{:else}
{#if visualsOn}
  <Background cover={track?.artPath ?? ''} {look} playing={!!track || demo} {audio} energy={mood.energy} />
{/if}
{#if cycling}
  <!-- A code name, for whoever is judging the looks; never on a real night. -->
  <p class="look-name">{look}</p>
{/if}

<!-- Who likes what, across the whole wall: in front of the visuals, behind
     every panel, so it never covers what someone has to read. -->
{#if social && people.length > 0}
  <div class="taste" aria-hidden="true">
    <Constellation {people} taste={room.taste} playingTrackId={track?.trackId ?? ''} {audio} playing={!!track || demo} palette={coverPalette} drawings={room.drawings} energy={mood.energy} />
  </div>
{/if}

<div class="screen" style:padding-bottom={lyricsHeight ? `calc(${lyricsHeight}px + 0.5rem)` : null}>
  <section class="now" aria-label={t('screen.nowPlaying')}>
    <!-- The room's mood, which the admins set; it picks the looks and their
         energy. In the cover's top-left corner, taking no room; with nothing
         playing there is no cover, and it would sit on the idle line. -->
    {#if track}
      <p class="mood" title={t(moodKey(mood.code))}>
        <span aria-hidden="true">{mood.emoji}</span>
        {t(moodKey(mood.code))}
      </p>
    {/if}

    <SpotifyBanner />

    {#if track && hidden}
      {#key track.trackId}
        <div class="track" in:fade={{ duration: CROSSFADE_MS }}>
          <div class="cover-wrap">
            <div class="cover placeholder riddle" aria-hidden="true">?</div>
          </div>
          <ProgressBar {track} />
          <h1 class="title">🎲 {t('quiz.guess')}</h1>
          <p class="artist">{t('screen.quizRound', { round: room.quiz.round })} · {quizLeft}</p>
        </div>
      {/key}
    {:else if track}
      {#key track.trackId}
        <div class="track" in:fade={{ duration: CROSSFADE_MS }}>
          <div class="cover-wrap">
            {#if track.artPath}
              <img class="cover" src={track.artPath} alt="" />
            {:else}
              <div class="cover placeholder" aria-hidden="true">♪</div>
            {/if}
            {#if winner}
              <CoverProfile
                userId={winner.id}
                name={winner.name}
                drawing={room.drawings[winner.id]}
                tags={winner.tags}
              />
            {:else if requester && social && !quizOn}
              <CoverProfile
                userId={requester.id}
                name={requester.name}
                drawing={room.drawings[requester.id]}
                tags={requester.tags}
              />
            {/if}
          </div>
          <ProgressBar {track} />
          <h1 class="title">{track.title}</h1>
          <p class="artist">{track.artist}{#if revealed(room.quiz) && room.quiz.year}{` · ${room.quiz.year}`}{/if}</p>
          {#if revealed(room.quiz)}
            <p class="quiz-result">
              {winner ? t('quiz.gotItPoints', { name: winner.name }) : t('quiz.nobody')}
            </p>
          {/if}
        </div>
      {/key}
    {:else if room.spotify.connected}
      <!-- DJAlgoRhythm only queues; something has to be playing for that to
           do anything, and on the appliance that is the Spotify app. -->
      <p class="idle">{t('screen.nothingPlaying')}</p>
    {/if}

    {#if quizOn}
      <div class="leaderboard">
        <h2>🏆 {t('quiz.scores')}</h2>
        {#if leaders.length}
          <ol>
            {#each leaders as leader (leader.userId)}
              <li><span class="place">{leader.place}.</span> <span class="name">{leader.name}</span> <span class="points">{leader.points}</span></li>
            {/each}
          </ol>
        {:else}
          <p class="hint">{t('quiz.noScores')}</p>
        {/if}
      </div>
    {:else}
      <div class="queue">
        <QueuePanel readonly {social} />
      </div>
    {/if}

    {#if !social && !room.connected}
      <p class="offline">{t('bar.reconnecting')}</p>
      {/if}
  </section>

  <!-- The pins stay on the wall until an admin unpins them, the social
       playlist off included: that is what pinning is for. Only the flowing
       chat goes with it. -->
  <section class="feed" aria-label={t('screen.chat')} aria-live="polite">
    {#if pins.length > 0}
      <div class="pins">
        <PinnedBar {pins} readonly />
      </div>
    {/if}
    {#if social}
      <div class="messages" bind:this={feed}>
        <!-- Holds the column at the bottom. An element of its own: the first
             message used to carry that job (margin-top: auto), and kept it while
             fading out, when Svelte takes a leaving element out of the flow, so
             every other message flew to the top before it vanished. -->
        <div class="spacer" aria-hidden="true"></div>
        <!-- Only before anyone has said anything: once the room has talked, an
             empty feed is a quiet minute, and the middle belongs to the
             constellation. -->
        {#if publicMessages.length === 0 && pins.length === 0}
          <p class="idle">{t('chat.empty')}</p>
        {/if}
        {#each messages as message (message.id)}
          <!-- In and out, and the rest glide: anchored to the bottom, every new
               message used to shove the older ones up in a single frame. Only
               messages added after the page rendered arrive this way, so a
               reload does not fade the whole history in. -->
          <div
            class="item"
            in:fly={{ y: FEED_RISE_PX, duration: FEED_ARRIVE_MS * feedMotion }}
            out:fade={{ duration: FEED_FADE_MS * feedMotion }}
            animate:flip={{ duration: FEED_ARRIVE_MS * feedMotion }}
          >
            <Message {message} readonly />
          </div>
        {/each}
      </div>
  {/if}
  </section>

  <aside class="codes" class:unseen={!social} aria-hidden={!social}>
    {#if social}
      <!-- With a WiFi of its own (the appliance), joining it is the way in: the
           captive portal opens the chat, so a second code would only compete. -->
      {#if room.invites?.guest && !wifiText}
        <figure>
          <Qr text={room.invites.guest} alt={t('invite.qrAltGuest')} />
          <figcaption>
            <strong>{t('screen.joinTitle')}</strong>
            <span>{t('screen.joinHint')}</span>
          </figcaption>
        </figure>
      {/if}

      {#if wifiText}
        <figure>
          <Qr text={wifiText} alt={t('screen.wifiAlt', { ssid: room.wifi.ssid })} />
          <figcaption>
            <strong>{t('screen.wifiTitle')}</strong>
            <dl class="creds">
              <dt>{t('wifi.name')}</dt>
              <dd>{room.wifi.ssid}</dd>
              {#if room.wifi.psk}
                <dt>{t('wifi.password')}</dt>
                <dd class="mono">{room.wifi.psk}</dd>
              {/if}
              {#if chatAddress}
                <dt>{t('screen.chatAddress')}</dt>
                <dd class="mono">{chatAddress}</dd>
              {/if}
            </dl>
          </figcaption>
        </figure>
      {/if}

      {#if people.length > 0}
        <!-- Who is here, and what the room has noticed about them. -->
        <PeopleBadges {people} taste={room.taste} playingTrackId={track?.trackId ?? ''} palette={coverPalette} />
      {/if}

      {#if !room.connected}
        <p class="offline">{t('bar.reconnecting')}</p>
      {/if}
    {/if}
  </aside>
</div>

<LyricsBar {audio} debug={lyricsDebug} bind:height={lyricsHeight} />
{/if}

<style>
  /* Scale with the display rather than the browser default: the same page has
     to read from across a room on a 1080p beamer and on a 4K TV. */
  :global(html) {
    font-size: clamp(15px, 1.15vw, 28px);
  }

  /* The big screen switched off: black, edge to edge, over everything. */
  .blackout {
    position: fixed;
    inset: 0;
    z-index: 100;
    background: #000;
  }

  .screen {
    display: grid;
    grid-template-columns: minmax(0, 1.1fr) minmax(0, 1.4fr) minmax(0, 0.75fr);
    gap: 1.25rem;
    height: 100vh;
    padding: 1.25rem;
    overflow: hidden;
    /* The moving background shows through; see lib/visuals. */
    position: relative;
    z-index: 1;
    /* Panels a little see-through, so the motion shows at their edges while
       their text keeps a calm backing. No backdrop-filter: at 4K it costs more
       than the whole background. */
    --veil: rgb(18 20 26 / 50%);
  }

  /* The social playlist off: the chat's and the codes' columns keep their
     place, empty and unseen, so the cover and the queue do not move. */
  .unseen {
    visibility: hidden;
  }

  section,
  aside {
    display: flex;
    flex-direction: column;
    min-height: 0;
    gap: 1rem;
  }

  .track {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    /* It sits straight on the moving background, so it brings its own shadow. */
    text-shadow: 0 0.1rem 0.6rem rgb(0 0 0 / 70%);
  }

  .cover-wrap {
    position: relative;
    width: min(100%, 42vh);
  }

  .cover {
    width: 100%;
    aspect-ratio: 1;
    object-fit: cover;
    border-radius: var(--radius);
    box-shadow: 0 1.5rem 3rem rgb(0 0 0 / 45%);
  }

  .placeholder {
    display: grid;
    place-items: center;
    background: var(--panel-raised);
    color: var(--accent);
    font-size: 6rem;
  }

  /* The song quiz's riddle in the cover's place. */
  .riddle {
    font-size: 10rem;
    font-weight: 800;
    animation: riddle 2.4s ease-in-out infinite;
  }

  @keyframes riddle {
    50% {
      transform: scale(1.06);
    }
  }

  .quiz-result {
    margin: 0.4rem 0 0;
    font-size: 1.5rem;
    font-weight: 700;
    color: var(--accent);
    text-shadow: 0 0.1rem 0.6rem rgb(0 0 0 / 60%);
  }

  /* The night's quiz scores, in the queue's place. */
  .leaderboard {
    flex: 1;
    min-height: 0;
    overflow: hidden;
    padding: 0.8rem 1rem;
    border-radius: var(--radius);
    background: var(--veil);
    font-size: 1.25rem;
  }

  .leaderboard h2 {
    margin: 0 0 0.5rem;
    font-size: 1.2em;
  }

  .leaderboard ol {
    margin: 0;
    padding: 0;
    list-style: none;
    display: grid;
    gap: 0.35rem;
  }

  .leaderboard li {
    display: flex;
    gap: 0.5rem;
    align-items: baseline;
  }

  .leaderboard .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .leaderboard .points {
    font-weight: 700;
    color: var(--accent);
  }

  .title {
    margin: 0.75rem 0 0;
    font-size: 2.2rem;
    line-height: 1.15;
  }

  .artist {
    margin: 0;
    font-size: 1.4rem;
    color: var(--dim);
  }

  .idle {
    color: var(--dim);
    font-size: 1.2rem;
  }

  .queue {
    /* The panel is sized for a phone drawer; on a wall it needs to be bigger. */
    font-size: 1.25rem;
    flex: 1;
    min-height: 0;
    overflow: hidden;
    /* No veil, like the chat: every row is a card of its own, and the
       constellation shows around them. What is left on the open background
       (the title, the empty-queue hint) brings its own shadow, like the
       track above. */
    text-shadow: 0 0.1rem 0.6rem rgb(0 0 0 / 70%);
    display: flex;
    flex-direction: column;
  }

  /* No veil of its own: each message brings its bubble, and the space
     around them shows the constellation. */
  .feed {
    overflow: hidden;
  }

  /* Above the flowing chat, as big as it, and never squeezed by it. */
  .pins {
    flex: none;
    padding: 1rem 1rem 0;
    font-size: 1.1rem;
  }

  /* Same layer as the visuals and painted after them; the screen's panels
     (z-index 1) and the lyrics stay on top. */
  .taste {
    position: fixed;
    inset: 0;
    z-index: 0;
    pointer-events: none;
  }

  /* Anchored to the bottom, where new messages arrive, so the space a
     message leaves when its minute is up opens at the top. A full column
     dissolves upwards into the constellation instead of ending at an edge. */
  .messages {
    /* The containing block for a message fading out, which Svelte positions
       absolutely so the others can glide; inside the scroller, not outside. */
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 1rem;
    overflow-y: auto;
    scrollbar-width: none;
    flex: 1;
    mask-image: linear-gradient(to bottom, transparent, #000 25%);
  }

  /* A growing spacer rather than justify-content: flex-end, which would cut
     an overflowing column off at the top where it can no longer scroll. It
     shrinks to nothing once the column is full. */
  .spacer {
    flex: 1 0 0;
  }

  .item {
    display: flex;
    flex-direction: column;
  }

  /* The column is as tall as the grid makes it, never as tall as what is in
     it: whatever does not fit would hang into the padding the lyrics bar sits
     in, behind the lyrics. So the QR code takes what the column has to spare
     (container units), and a last resort clips at the column, not under the
     bar. */
  .codes {
    justify-content: flex-start;
    container-type: size;
    overflow: hidden;
  }

  /* Room for the caption and the people below the code; a code smaller than
     the floor would not scan from across the room. */
  .codes figure :global(.qr) {
    width: min(100%, max(9rem, 100cqh - 25rem));
    margin-inline: auto;
  }

  figure {
    margin: 0;
    padding: 1rem;
    border-radius: var(--radius);
    background: var(--veil);
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  figcaption {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    text-align: center;
  }

  figcaption strong {
    font-size: 1.2rem;
    color: var(--accent);
  }

  /* Label and value on one line, the labels lined up in their own column so
     nobody types the network name as the password. */
  .creds {
    margin: 0.4rem auto 0;
    display: grid;
    grid-template-columns: auto auto;
    justify-content: center;
    align-items: baseline;
    gap: 0.3rem 0.6rem;
    text-align: left;
  }

  .creds dt {
    font-size: 0.8rem;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: var(--dim);
    text-align: right;
  }

  /* Sized to the column, so a long address stays on its one line. */
  .creds dd {
    margin: 0;
    font-size: clamp(0.85rem, 3.4cqw, 1.15rem);
    font-weight: 600;
    overflow-wrap: anywhere;
  }

  .mono {
    font-family: ui-monospace, monospace;
    overflow-wrap: normal;
    word-break: keep-all;
  }

  .offline {
    color: #f0d9a8;
    text-align: center;
  }

  /* A portrait or small screen: stack instead of squeezing three columns. */
  @media (max-aspect-ratio: 1/1) {
    /* Each row as tall as what is in it. With plain auto rows and the
       sections' min-height: 0 the grid squeezed all three into one screen
       height, and the chat slid up over the title and the cover. */
    .screen {
      grid-template-columns: 1fr;
      grid-auto-rows: max-content;
      height: auto;
      min-height: 100vh;
      overflow: visible;
    }

    section,
    aside {
      min-height: auto;
    }

    /* Stacked, there is no remaining height for the queue to fill. */
    .queue {
      flex: none;
      max-height: 40vh;
    }

    .messages {
      max-height: 60vh;
    }

    .codes {
      container-type: normal;
      overflow: visible;
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
    }

    .codes figure :global(.qr) {
      width: 100%;
    }
  }

  /* The room's mood, at the top in the middle, over the open wall. */
  /* In the cover's top-left corner, inside the artwork. */
  .now {
    position: relative;
  }

  .mood {
    position: absolute;
    top: 0.75rem;
    left: 0.75rem;
    z-index: 2;
    white-space: nowrap;
    margin: 0;
    padding: 0.25rem 1.1rem 0.25rem 0.8rem;
    border-radius: 999px;
    /* Dark enough to read over a label's logo in the artwork's corner. */
    background: rgb(0 0 0 / 68%);
    color: var(--fg);
    font-size: 1.5rem;
    font-weight: 600;
    display: flex;
    gap: 0.5rem;
    align-items: center;
  }

  .look-name {
    position: fixed;
    top: calc(env(safe-area-inset-top, 0px) + 4.2rem);
    left: 50%;
    transform: translateX(-50%);
    z-index: 4;
    margin: 0;
    padding: 0.1rem 0.6rem;
    border-radius: 999px;
    background: rgb(0 0 0 / 55%);
    color: var(--dim);
    font: 0.8rem ui-monospace, monospace;
  }
</style>
