<script>
  // Karaoke lyrics across the bottom of the big screen: the line being sung,
  // the next one, and a countdown through long pauses.
  //
  // Lyrics are shown as soon as the server has them (it already matched the
  // version by duration), and checked against the singing while they play
  // (lib/lyrics.js): a confirmed check corrects an offset of up to a few seconds, a failed one
  // takes them off the screen for the rest of the song. ?lyricsdebug shows the
  // check's state, for tuning on the box.
  import { fade } from 'svelte/transition';
  import { room } from './room.svelte.js';
  import { currentLine, positionAt, STEP_MS, verdict } from './lyrics.js';
  import { onFrame } from './frame.js';

  /** @type {{audio: import('./visuals/audio.js').AudioLevels, debug?: boolean, height?: number}} */
  let { audio, debug = false, height = $bindable(0) } = $props();

  /** The check starts judging after this much listening... */
  const FIRST_CHECK_MS = 30000;
  /** ...looks again this often... */
  const CHECK_EVERY_MS = 10000;
  /** ...and decides for good after this much. */
  const LAST_CHECK_MS = 60000;
  /** A position jump larger than this is a seek: what was heard no longer lines up. */
  const SEEK_MS = 2000;
  /** How fast a found offset is applied, per frame. */
  const OFFSET_EASE = 0.05;
  /**
   * Playing this long while the box hears (almost) nothing means the music is
   * elsewhere, on a Chromecast group: nothing to check against, so the lyrics
   * stay up unchecked rather than failing a comparison with silence.
   */
  const DEAF_AFTER_MS = 20000;
  /** ...where "almost" is less than this share of audible samples. */
  const AUDIBLE_SHARE = 0.2;

  /** The check: 'pending' | 'confirmed' | 'failed' | 'undecidable' | 'unchecked'. */
  let check = $state({ state: 'pending', offsetMs: 0, score: 0 });
  // Followed every frame, but plain variables: the page only changes when
  // the line on it does (line below), not 60 times a second.
  let shownOffset = 0;
  /** The line being sung, the next one and the countdown; written only when they change. */
  let line = $state(null);
  /** Where in the song the screen is, for the debug line, four times a second. */
  let position = $state(null);
  /** How much of this track the check has heard, for the debug line. */
  let heardMs = $state(0);

  /** Per-track listening buffer: vocal samples from fromMs, one per step. */
  let listening = { trackId: '', fromMs: 0, samples: [], audible: 0, nextCheckMs: FIRST_CHECK_MS };

  const lines = $derived(
    room.lyrics && room.playback && room.lyrics.trackId === room.playback.trackId ? room.lyrics.lines : [],
  );
  const visible = $derived(!!line && check.state !== 'failed');
  const countdown = $derived(line?.gapMs ? Math.ceil(line.gapMs / 1000) : 0);

  // Hidden, the bar takes no room: the screen's columns get their height back.
  $effect(() => {
    if (!visible) height = 0;
  });

  // The clock, once per frame while lyrics may be up.
  $effect(() => {
    if (!lines.length || check.state === 'failed') {
      line = null;
      return undefined;
    }

    const target = check.offsetMs;
    let shown = '';
    let lastDebug = 0;
    return onFrame((at) => {
      shownOffset += (target - shownOffset) * OFFSET_EASE;
      const playingAt = positionAt(room.playback, at);
      const next = playingAt === null ? null : currentLine(lines, playingAt - shownOffset);
      const key = next ? `${next.index}|${next.text}|${next.next}|${next.gapMs ? Math.ceil(next.gapMs / 1000) : 0}` : '';
      if (key !== shown) {
        shown = key;
        line = next;
      }
      if (debug && at - lastDebug > 250) {
        lastDebug = at;
        position = playingAt;
      }
    });
  });

  // A new track starts unchecked, with nothing heard.
  $effect(() => {
    const trackId = room.lyrics?.trackId ?? '';
    if (trackId === listening.trackId) return;

    listening = { trackId, fromMs: 0, samples: [], audible: 0, nextCheckMs: FIRST_CHECK_MS };
    check = { state: 'pending', offsetMs: 0, score: 0 };
    shownOffset = 0;
    heardMs = 0;
  });

  // Listening: a vocal sample every step, judged now and then.
  $effect(() => {
    if (!lines.length) return;

    const timer = setInterval(() => listen(lines), STEP_MS);

    return () => clearInterval(timer);
  });

  function listen(current) {
    if (check.state !== 'pending') return;

    const at = positionAt(room.playback, performance.now());
    const heard = audio.vocal();

    if (at === null || !room.playback?.playing) return;
    if (heard === null) {
      // Still attaching to the source (a screen loaded mid-song): wait.
      if (!audio.settled) return;
      // No real audio here (not the box): the lyrics go unchecked.
      check = { state: 'unchecked', offsetMs: 0, score: 0 };
      return;
    }

    // Silence is not singing: a quiet passage reads as a pause, which it is.
    const vocal = heard.audible ? heard.ratio : 0;

    const expected = listening.fromMs + listening.samples.length * STEP_MS;
    if (!listening.samples.length || Math.abs(at - expected) > SEEK_MS) {
      listening.fromMs = at;
      listening.samples = [];
      listening.audible = 0;
      listening.nextCheckMs = FIRST_CHECK_MS;
    }

    // Fill a skipped tick with the last value rather than shifting the rest.
    while (listening.fromMs + listening.samples.length * STEP_MS < at - STEP_MS) {
      listening.samples.push(listening.samples.at(-1) ?? vocal);
    }
    listening.samples.push(vocal);
    if (heard.audible) listening.audible++;

    heardMs = listening.samples.length * STEP_MS;
    if (heardMs >= DEAF_AFTER_MS && listening.audible < AUDIBLE_SHARE * listening.samples.length) {
      check = { state: 'unchecked', offsetMs: 0, score: 0 };
      return;
    }
    if (heardMs < listening.nextCheckMs) return;

    listening.nextCheckMs += CHECK_EVERY_MS;
    check = verdict(current, listening.samples, listening.fromMs, heardMs >= LAST_CHECK_MS);
  }
</script>

{#if visible}
  <div class="lyrics" bind:clientHeight={height} transition:fade={{ duration: 400 }}>
    {#key line.text || countdown}
      <p class="line" in:fade={{ duration: 200 }}>
        {#if line.text}
          {line.text}
        {:else if countdown}
          ♪ {countdown} ♪
        {:else}
          ♪
        {/if}
      </p>
    {/key}
    <p class="next">{line.next}</p>
  </div>
{/if}

{#if debug}
  <p class="debug">
    lyrics {check.state} · score {check.score.toFixed(2)} · offset {Math.round(check.offsetMs)} ms ·
    heard {Math.round(heardMs / 1000)} s · at {Math.round((position ?? 0) / 100) / 10} s
  </p>
{/if}

<style>
  .lyrics {
    position: fixed;
    inset: auto 0 0 0;
    z-index: 2;
    padding: 1rem 2rem 1.4rem;
    text-align: center;
    /* Dark at the bottom edge, fading into the visuals above. */
    background: linear-gradient(to top, rgb(10 12 18 / 88%), rgb(10 12 18 / 55%) 70%, transparent);
    pointer-events: none;
  }

  .line {
    margin: 0;
    font-size: clamp(1.6rem, 3.2vw, 4rem);
    font-weight: 700;
    line-height: 1.15;
    color: #fff;
    text-shadow: 0 0.1em 0.4em rgb(0 0 0 / 70%);
    overflow-wrap: anywhere;
  }

  .next {
    margin: 0.4rem 0 0;
    min-height: 1.3em;
    font-size: clamp(1rem, 1.6vw, 2rem);
    color: rgb(255 255 255 / 55%);
    overflow-wrap: anywhere;
  }

  .debug {
    position: fixed;
    top: 0.5rem;
    right: 0.5rem;
    z-index: 3;
    margin: 0;
    padding: 0.2rem 0.5rem;
    font: 0.8rem monospace;
    color: #9f9;
    background: rgb(0 0 0 / 70%);
  }
</style>
