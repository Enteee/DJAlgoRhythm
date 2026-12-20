<script>
  // The taste constellation on the big screen: everyone online as a dot,
  // linked to whoever stood behind the same songs, drifting into crews the
  // AI names, with the people behind the playing song glowing in the middle.
  // It spans the whole screen behind the panels (see Screen.svelte); the
  // people list in the right column carries the awards. Read-only, like all
  // of the wall.
  import { untrack } from 'svelte';
  import { fade } from 'svelte/transition';
  import {
    crewColor,
    crewColors,
    crewLabelAt,
    edgeKey,
    newEdges,
    seedPosition,
    settle,
    SETTLED,
    step,
    projected,
    dislikes,
    backbone,
    BACKBONE_PER_PERSON,
    reachOf,
    hash,
    fitScale,
  } from './constellation.js';
  import { activityOf, BADGES, badgesOf, crewMembership, playingSupporters, presentAwards } from './taste.js';
  import { markOf } from './mark.js';
  import Avatar from './Avatar.svelte';
  import { CYCLE_MS, oneAt } from './cycle.js';
  import { known } from './tags.js';
  import { kickLevel } from './visuals/kick.js';
  import { FALLBACK_PALETTE } from './visuals/palette.js';

  /**
   * @type {{
   *   people: Array<{id: string, name: string, role: string, away?: boolean}>,
   *   taste: {songs: Array<object>, edges: Array<object>, crews: Array<object>, awards: Array<object>} | null,
   *   playingTrackId?: string,
   *   audio?: import('./visuals/audio.js').AudioLevels | null,
   *   playing?: boolean,
   *   palette?: number[][] | null,
   *   drawings?: Record<string, object>,
   * }}
   */
  let {
    people,
    taste,
    playingTrackId = '',
    audio = null,
    playing = false,
    palette = null,
    drawings = {},
  } = $props();

  /** How much bigger than their dot someone's drawing is drawn. */
  const AVATAR_GROWTH = 9;

  // The crews wear the cover's colours, like the background (crewColors);
  // the people list computes the same from the same inputs.
  const colors = $derived(crewColors((taste?.crews ?? []).map((crew) => crew.id), palette ?? FALLBACK_PALETTE));
  /** How much bigger the most active people's names get, at most. */
  const NAME_GROWTH_MAX = 1.35;
  /** How much a name grows per doubling of the songs someone stood behind or voted on. */
  const NAME_GROWTH = 0.15;
  /** A name's size before it grows, in rem. */
  const NAME_SIZE = 0.85;
  const activity = $derived(activityOf(taste));
  /**
   * How big someone's name is: 1 for nobody, 1.25 for one song, 1.5 for three,
   * up to NAME_GROWTH_MAX. Logarithmic, so the busiest guest stands out without
   * a wall of giant names.
   */
  function nameScale(userId) {
    return Math.min(NAME_GROWTH_MAX, 1 + NAME_GROWTH * Math.log2(1 + (activity.get(userId) ?? 0)));
  }

  /**
   * How far a link is through its fading: 1 at a whole song's strength, 0 at
   * the server's floor (half a song, linkFloor in taste_graph.go), where it
   * is about to go. Links fade after their song played and a downvote takes
   * strength off them, so most arrive with a fraction.
   */
  function fadingOf(weight) {
    return Math.min(1, Math.max(0, (weight - LINK_FLOOR) / (1 - LINK_FLOOR)));
  }

  /** A link's width for its strength, scaled by its depth like everything else. */
  function linkWidth(weight, depth) {
    const width =
      weight < 1
        ? LINK_BASE * (LINK_FADED + (1 - LINK_FADED) * fadingOf(weight))
        : Math.min(LINK_MAX, LINK_BASE + LINK_PER_SONG * (weight - 1));
    return width * depth;
  }

  /** How bright a link is for its strength: one shared song stays in the background, a fading one dims further. */
  function linkStrength(weight) {
    if (weight < 1) return LINK_FAINTEST * (LINK_FADED + (1 - LINK_FADED) * fadingOf(weight));
    return LINK_FAINTEST + (1 - LINK_FAINTEST) * Math.min(1, (weight - 1) / (LINK_FULL_SONGS - 1));
  }

  /** A link inside a crew wears the crew's colour; one across crews stays white (null: the stylesheet's). */
  function crewLinkColor(edge) {
    const crew = crewOf.get(edge.a);
    return crew && crew === crewOf.get(edge.b) ? colorOf(crew) : null;
  }

  /** A crew's colour now, grey for nobody's crew. */
  function colorOf(crewId) {
    return crewId ? (colors.get(crewId) ?? crewColor(crewId)) : 'var(--dim)';
  }

  /** How far, in px, a dot swells on the kick; the people behind the playing song twice that. */
  const KICK_SWELL = 5;
  /** How far, in px, a dot breathes with the bass between kicks; twice that for the playing song's people. */
  const BASS_SWELL = 2.5;
  /**
   * How hard a kick pushes each dot away from the middle of its crew, in px
   * per frame; the physics pulls it back. About 16 px out and home again, 32
   * for the people behind the playing song.
   */
  const KICK_PUSH = 3;
  /** How long a cut link's snap takes, and how long the song that cut it stays. */
  const CUT_MS = 1200;
  const CUT_COVER_MS = 3000;
  /** How far into the snap (0-1) the song that cut it appears. */
  const CUT_COVER_AFTER = 0.5;
  /** How long a weakened link shudders. */
  const SHUDDER_MS = 800;
  /** How hard the two ends of a cut link push apart, in px per frame. */
  const RECOIL_PUSH = 4;
  /** A new link's cover: this big (px, before depth), this far above its title, this rounded. */
  const COVER_SIZE = 44;
  const COVER_GAP = 26;
  const COVER_ROUND = 6;
  /** How much nearer the camera comes on a kick: a small bump towards the map. */
  const CAMERA_KICK = 0.04;
  /**
   * How a link shows its strength, the songs two people stood behind
   * together: this wide for one song, wider by LINK_PER_SONG for each more,
   * up to LINK_MAX (px, before depth)...
   */
  const LINK_BASE = 1.5;
  const LINK_PER_SONG = 3.5;
  const LINK_MAX = 12;
  /** ...and this faint for one song, whole from LINK_FULL_SONGS on. */
  const LINK_FAINTEST = 0.35;
  const LINK_FULL_SONGS = 3;
  /** The weakest link the server sends (its linkFloor): half a song. */
  const LINK_FLOOR = 0.5;
  /** How much of a single song's width and brightness a link has left just before it goes. */
  const LINK_FADED = 0.35;
  /** How visible the middle of the map's depth is; the near side is whole, the back fades... */
  const FADE_MIDDLE = 0.85;
  /** ...this fast per unit of perspective scale... */
  const FADE_PER_DEPTH = 1.5;
  /** ...down to this, so nobody at the back vanishes. */
  const FADE_FLOOR = 0.4;
  /** How dim someone who just left is drawn, on top of their depth. */
  const AWAY_DIM = 0.4;
  /** How fast the links follow the mids: a little smoothing, so they shimmer rather than flicker. */
  const MID_FOLLOW = 0.15;
  /**
   * The graph's own kick detector. The levels' beat is tuned for the
   * background (1.4x a slow average, so nothing flickers), and on loud,
   * mastered dance music it fired about once in six seconds: the graph never
   * moved. A kick here is the bass this far above its own recent average...
   */
  const KICK_RATIO = 1.15;
  /** ...over this much bass at least, so a quiet passage does not count... */
  const KICK_FLOOR = 0.35;
  /** ...no more often than this... */
  const KICK_COOLDOWN_MS = 300;
  /** ...against an average that follows the bass this fast, per frame. */
  const KICK_AVERAGE_FOLLOW = 0.1;

  /** Above this many people only the ones that matter right now keep a name. */
  const LABEL_LIMIT = 40;
  /** How long a new link shows the song that made it. */
  const FLASH_MS = 4000;
  /** One slow turn of the whole map, so the wall never looks frozen. */
  const TURN_MS = 120_000;
  /** How much faster than that busy music turns it: up to this many times, with the mids and the bass. */
  const TURN_ENERGY = 3;
  /** How much a kick adds to the turn, in turns per minute, fading with the kick. */
  const TURN_KICK = 1.5;
  const ADMIN_ROLES = new Set(['owner', 'admin']);

  const reducedMotion =
    typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;

  let width = $state(0);
  let height = $state(0);

  // The simulation's own state is plain, not reactive: it changes sixty times
  // a second and only `frame` below tells the drawing to catch up.
  /** @type {Map<string, {id: string, x: number, y: number, vx: number, vy: number, crew?: string, glow?: boolean}>} */
  const sim = new Map();
  let frame = $state(0);
  let running = false;

  const online = $derived(new Set(people.map((person) => person.id)));
  const songs = $derived(new Map((taste?.songs ?? []).map((song) => [song.trackId, song])));
  const allEdges = $derived((taste?.edges ?? []).filter((edge) => online.has(edge.a) && online.has(edge.b)));
  // What is drawn and pulled on: a backbone of those (constellation.js), so a
  // big party is not a hairball. The playing song's links and new ones that
  // are flashing are always in it.
  const edges = $derived(
    backbone(
      allEdges,
      BACKBONE_PER_PERSON,
      (edge) => (glowing.has(edge.a) && glowing.has(edge.b)) || flashes.has(edgeKey(edge.a, edge.b)),
    ),
  );
  // Only members tied by links to enough of their crew who are here wear it
  // (crewMembership): a crew held together by someone who left has no lines.
  const crewOf = $derived(crewMembership(taste, online));
  const glowing = $derived(playingSupporters(taste, playingTrackId));
  const awards = $derived(presentAwards(taste, online));

  // The music: the kick drum (held and fading, the same kickLevel the
  // background's looks use) and the mids, read from the same AudioLevels as
  // the background, which hands both the same reading per frame. Nothing
  // moves with reduced motion; without a real source the stand-in only
  // breathes, so the links breathe and nothing kicks.
  const listening = $derived(!!audio && playing && !reducedMotion);
  let kick = $state(0);
  let mid = $state(0);
  let bass = $state(0);

  $effect(() => {
    if (!listening) {
      kick = 0;
      mid = 0;
      bass = 0;
      return;
    }

    let last = performance.now();
    let request = 0;
    let bassAverage = 0;
    let lastKick = -Infinity;
    const listen = (now) => {
      const dt = Math.min(0.1, (now - last) / 1000);
      last = now;

      const levels = audio.levels(now, playing);
      const hit =
        levels.beat ||
        (levels.bass > bassAverage * KICK_RATIO && levels.bass > KICK_FLOOR && now - lastKick > KICK_COOLDOWN_MS);
      bassAverage += (levels.bass - bassAverage) * KICK_AVERAGE_FOLLOW;
      if (hit) lastKick = now;

      kick = kickLevel(kick, hit ? 1 : 0, dt);
      mid += (levels.mid - mid) * MID_FOLLOW;
      // Squared, so the loud moments stand out from a bass that is always there.
      bass = levels.bass * levels.bass;
      if (hit) push();

      request = requestAnimationFrame(listen);
    };
    request = requestAnimationFrame(listen);

    return () => cancelAnimationFrame(request);
  });

  /**
   * The kick through the physics: every dot gets a push away from the middle
   * of its crew (or of everyone without one), and the springs and the anchor
   * pull the graph back together. It breathes with the music and stays where
   * it is, so names stay readable.
   */
  function push() {
    const nodes = [...sim.values()];
    if (nodes.length < 2) return;

    const centres = new Map();
    for (const node of nodes) {
      const centre = centres.get(node.crew ?? '') ?? { x: 0, y: 0, z: 0, count: 0 };
      centre.x += node.x;
      centre.y += node.y;
      centre.z += node.z ?? 0;
      centre.count++;
      centres.set(node.crew ?? '', centre);
    }

    for (const node of nodes) {
      const centre = centres.get(node.crew ?? '');
      let dx = node.x - centre.x / centre.count;
      let dy = node.y - centre.y / centre.count;
      let dz = (node.z ?? 0) - centre.z / centre.count;
      let length = Math.hypot(dx, dy, dz);
      if (length < 1) {
        // Alone in its crew, or dead centre: any way out will do.
        const way = Math.random() * 2 * Math.PI;
        dx = Math.cos(way);
        dy = Math.sin(way);
        dz = 0;
        length = 1;
      }

      const strength = KICK_PUSH * (node.glow ? 2 : 1);
      node.vx += (dx / length) * strength;
      node.vy += (dy / length) * strength;
      node.vz = (node.vz ?? 0) + (dz / length) * strength;
    }

    wake();
  }

  /** How bright the links are: following the mids while music plays, as they were otherwise. */
  const linkOpacity = $derived(listening ? 0.35 + 0.65 * Math.min(1, mid * 1.5) : 1);

  // Everyone's dot, drawing and name at the size the room per person allows:
  // a big wall with a few guests draws them large, a crowd small enough not
  // to pile up (fitScale).
  const fit = $derived(fitScale(width, height, people.length));

  /** A dot's radius: its size, plus the bass and the kick, twice as much for the playing song's people. */
  function radiusOf(glows) {
    const music = BASS_SWELL * bass + KICK_SWELL * kick;

    return glows ? 10 + 2 * music : 7 + music;
  }
  // The same badges as the people list, after each name; the award line there
  // says what they mean.
  const badges = $derived(badgesOf(people, awards, glowing));

  /** Counts up every CYCLE_MS: someone's emoji show one at a time. */
  let cycleStep = $state(0);
  $effect(() => {
    const timer = setInterval(() => (cycleStep += 1), CYCLE_MS);
    return () => clearInterval(timer);
  });

  /** The one badge the room gave someone, after their name, in turn. */
  function badgeText(person) {
    const badge = oneAt(badges.get(person.id) ?? [], cycleStep, hash(person.id));
    return badge ? BADGES[badge] : '';
  }

  /** The one profile label someone picked, before their name, in turn. */
  function labelText(person) {
    return oneAt(known(person.tags), cycleStep, hash(person.id))?.emoji ?? '';
  }
  const labelled = $derived.by(() => {
    if (people.length <= LABEL_LIMIT) return online;
    const out = new Set(glowing);
    for (const award of awards) for (const id of award.userIds) out.add(id);
    return out;
  });

  // Keep the simulation's nodes in step with who is here and what links them.
  $effect(() => {
    if (!width || !height) return;

    for (const id of sim.keys()) {
      if (!online.has(id)) sim.delete(id);
    }

    for (const person of people) {
      let node = sim.get(person.id);
      if (!node) {
        node = { id: person.id, ...seedPosition(person.id, width, height), vx: 0, vy: 0, vz: 0 };
        sim.set(person.id, node);
      }
      node.crew = crewOf.get(person.id);
      node.glow = glowing.has(person.id);
    }

    // A new link moves people too, not only a new person.
    void edges;
    untrack(wake);
  });

  /** Starts the simulation, or settles it at once when nothing may move. */
  function wake() {
    const nodes = [...sim.values()];

    if (reducedMotion) {
      settle(nodes, edges, width, height);
      frame++;
      return;
    }

    if (running) return;
    running = true;

    const tick = () => {
      const moved = step([...sim.values()], edges, width, height);
      frame++;

      if (moved < SETTLED * sim.size) {
        running = false;
        return;
      }
      requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
  }

  // New links flash with the song that made them. The first map that
  // arrives is not news, so it draws without fireworks.
  /** @type {Map<string, {trackId: string, until: number}>} */
  let flashes = $state(new Map());
  /** @type {Array<{a: string, b: string, trackIds: string[]}> | null} */
  let previousEdges = null;

  $effect(() => {
    const current = taste?.edges ?? [];
    untrack(() => flashNew(current));
  });

  // Links a downvote cut snap, links it only weakened shudder (dislikes(),
  // constellation.js). Only links that were on the wall: both people still
  // here and the link drawn last time. Links that fade out with time, and a
  // downvote between two people who were never linked, show nothing.
  /** @type {Map<string, {a: string, b: string, trackId: string, started: number}>} */
  let cuts = $state(new Map());
  /** @type {Map<string, number>} link key to when its shudder ends */
  let shudders = $state(new Map());
  /** The previous map's links between people here, with its songs, and the keys that were drawn. */
  let previousTaste = null;
  let previousDrawn = new Set();

  $effect(() => {
    const songsNow = taste?.songs ?? [];
    void allEdges;
    untrack(() => noticeDislikes({ edges: allEdges, songs: songsNow }));
  });

  /** Starts the snaps and shudders for what changed since the previous map. */
  function noticeDislikes(current) {
    const started = performance.now();
    const nextCuts = new Map(cuts);
    const nextShudders = new Map(shudders);

    for (const hit of dislikes(previousTaste, current)) {
      const key = edgeKey(hit.a, hit.b);
      if (!previousDrawn.has(key) || !online.has(hit.a) || !online.has(hit.b)) continue;

      if (hit.kind === 'cut') {
        nextCuts.set(key, { a: hit.a, b: hit.b, trackId: hit.trackId, started });
        recoil(hit.a, hit.b);
      } else {
        nextShudders.set(key, started + SHUDDER_MS);
      }
    }

    if (nextCuts.size !== cuts.size) {
      cuts = nextCuts;
      setTimeout(() => {
        const later = performance.now();
        cuts = new Map([...cuts].filter(([, cut]) => later - cut.started < CUT_COVER_MS));
      }, CUT_COVER_MS + 50);
    }
    if (nextShudders.size !== shudders.size) {
      shudders = nextShudders;
      setTimeout(() => {
        const later = performance.now();
        shudders = new Map([...shudders].filter(([, until]) => until > later));
      }, SHUDDER_MS + 50);
    }

    previousTaste = current;
    previousDrawn = new Set(edges.map((edge) => edgeKey(edge.a, edge.b)));
  }

  /** The two ends of a cut link push apart, so the split is felt in the movement too. */
  function recoil(aId, bId) {
    if (reducedMotion) return;

    const a = sim.get(aId);
    const b = sim.get(bId);
    if (!a || !b) return;

    let dx = b.x - a.x;
    let dy = b.y - a.y;
    let dz = (b.z ?? 0) - (a.z ?? 0);
    const length = Math.hypot(dx, dy, dz) || 1;
    dx /= length;
    dy /= length;
    dz /= length;
    a.vx -= dx * RECOIL_PUSH;
    a.vy -= dy * RECOIL_PUSH;
    a.vz = (a.vz ?? 0) - dz * RECOIL_PUSH;
    b.vx += dx * RECOIL_PUSH;
    b.vy += dy * RECOIL_PUSH;
    b.vz = (b.vz ?? 0) + dz * RECOIL_PUSH;
    wake();
  }

  /** Marks the links in current that previousEdges did not have. */
  function flashNew(current) {
    if (previousEdges !== null) {
      const now = Date.now();
      const next = new Map(flashes);
      for (const edge of newEdges(previousEdges, current)) {
        next.set(edgeKey(edge.a, edge.b), { trackId: edge.trackIds[0], until: now + FLASH_MS });
      }
      if (next.size !== flashes.size) {
        flashes = next;
        setTimeout(() => {
          const later = Date.now();
          flashes = new Map([...flashes].filter(([, flash]) => flash.until > later));
        }, FLASH_MS + 50);
      }
    }
    previousEdges = current;
  }

  // The slow turn, its own loop: the layout settles and stops, the turn
  // goes on. With music it follows the music: busier passages turn it faster
  // and every kick gives it a nudge, quiet ones fall back to the slow turn.
  // Only the positions turn, the names stay upright. None with reduced motion.
  let angle = $state(0);
  /** The turn loop's frame time, for the animations drawn per frame (the snap). */
  let clock = $state(performance.now());
  $effect(() => {
    if (reducedMotion) return;

    const resting = (2 * Math.PI) / TURN_MS;
    const nudge = (TURN_KICK * 2 * Math.PI) / 60_000;
    let last = performance.now();
    let request = 0;
    const turn = (now) => {
      const dt = now - last;
      last = now;

      // kick, mid and bass stay 0 while the graph is not listening.
      const energy = Math.min(1, (mid + bass) / 1.5);
      const speed = resting * (1 + TURN_ENERGY * energy) + nudge * kick;
      angle = (angle + speed * dt) % (2 * Math.PI);
      clock = now;
      request = requestAnimationFrame(turn);
    };
    request = requestAnimationFrame(turn);

    return () => cancelAnimationFrame(request);
  });

  // What the drawing reads, turned in 3D; `frame` is what makes it re-read after
  // a step of the layout.
  const drawn = $derived.by(() => {
    void frame;
    const zoom = 1 + CAMERA_KICK * kick;
    const nodes = [...sim.values()];
    const reach = reachOf(nodes, width, height);
    return nodes.map((node) => projected(node, angle, width, height, zoom, reach));
  });
  const at = $derived(new Map(drawn.map((node) => [node.id, node])));
  // Back to front, so the near side is drawn over the far one.
  const byDepth = $derived([...people].sort((a, b) => (at.get(a.id)?.depth ?? 0) - (at.get(b.id)?.depth ?? 0)));

  /**
   * How visible something at this depth is: whole on the near side, fading
   * towards the back, never below FADE_FLOOR so nobody vanishes.
   */
  function fadeOf(depth) {
    return Math.min(1, Math.max(FADE_FLOOR, FADE_MIDDLE + (depth - 1) * FADE_PER_DEPTH));
  }
  const crewLabels = $derived(
    (taste?.crews ?? [])
      .filter((crew) => crew.name)
      .map((crew) => ({ crew, centre: crewLabelAt(drawn, crew.members.filter((id) => crewOf.get(id) === crew.id)) }))
      .filter((label) => label.centre),
  );
</script>

<!-- A song at the middle of a link: its cover (when it has one) above its
     title, as near or far as the link itself. A new link shows the song that
     made it; a cut one, after a thumbs down, the song that broke it. -->
{#snippet songAt(song, a, b, prefix)}
  <g
    class="because"
    transform="translate({(a.x + b.x) / 2} {(a.y + b.y) / 2}) scale({(a.depth + b.depth) / 2})"
    transition:fade
  >
    {#if song.artPath}
      <image
        href={song.artPath}
        x={-COVER_SIZE / 2}
        y={-COVER_SIZE - COVER_GAP}
        width={COVER_SIZE}
        height={COVER_SIZE}
        clip-path="url(#because-cover)"
        preserveAspectRatio="xMidYMid slice"
      />
      <rect class="cover-edge" x={-COVER_SIZE / 2} y={-COVER_SIZE - COVER_GAP} width={COVER_SIZE} height={COVER_SIZE} rx={COVER_ROUND} />
    {/if}
    <text y={-6}>{#if prefix}<tspan class="thumb">{prefix}</tspan>{/if}{song.title}</text>
  </g>
{/snippet}

<div class="sky" bind:clientWidth={width} bind:clientHeight={height}>
  {#if width && height}
    <svg viewBox="0 0 {width} {height}" {width} {height} role="img" aria-hidden="true" class:listening>
      <!-- Everyone's own mark (lib/mark.js), the gradient their name is
           written in, here and on their phone: how someone finds themselves.
           CSS angles start at the top and SVG's at the left, hence the -90. -->
      <defs>
        <!-- The rounded corners of a new link's cover. -->
        <clipPath id="because-cover">
          <rect x={-COVER_SIZE / 2} y={-COVER_SIZE - COVER_GAP} width={COVER_SIZE} height={COVER_SIZE} rx={COVER_ROUND} />
        </clipPath>
        {#each people as person (person.id)}
          {@const mark = markOf(person.id)}
          <linearGradient id="mark-{person.id}" gradientTransform="rotate({mark.angle - 90} 0.5 0.5)">
            <stop offset="0" stop-color={mark.from} />
            <stop offset="1" stop-color={mark.to} />
          </linearGradient>
        {/each}
      </defs>

      <!-- Keyed by the name too: a renamed crew's old name fades out as the
           new one fades in, in the crew's colour, at the same place. -->
      {#each crewLabels as { crew, centre } (`${crew.id}:${crew.name}`)}
        <text class="crew" x={centre.x} y={centre.y} fill={colorOf(crew.id)} transition:fade>{crew.name}</text>
      {/each}

      {#each edges as edge (edgeKey(edge.a, edge.b))}
        {@const a = at.get(edge.a)}
        {@const b = at.get(edge.b)}
        {@const flash = flashes.get(edgeKey(edge.a, edge.b))}
        {#if a && b}
          <line
            class="link"
            class:flash={!!flash}
            class:hot={glowing.has(edge.a) && glowing.has(edge.b)}
            x1={a.x}
            y1={a.y}
            x2={b.x}
            y2={b.y}
            stroke-width={linkWidth(edge.weight, (a.depth + b.depth) / 2) +
              (glowing.has(edge.a) && glowing.has(edge.b) ? 2 * kick : 0)}
            class:shudder={!reducedMotion && shudders.has(edgeKey(edge.a, edge.b))}
            stroke-opacity={linkOpacity * linkStrength(edge.weight) * fadeOf((a.depth + b.depth) / 2)}
            style:stroke={flash || (glowing.has(edge.a) && glowing.has(edge.b)) ? null : crewLinkColor(edge)}
          />
          {#if flash && songs.get(flash.trackId)}
            <!-- The song that made the link: its cover above its title, at the
                 link's middle, as near or far as the link itself. -->
            {@render songAt(songs.get(flash.trackId), a, b, '')}
          {/if}
        {/if}
      {/each}

      <!-- A link a downvote cut: it snaps red in the middle, its halves pull
           back to their dots and fade, and the downvoted song shows at the
           break with a thumbs down. -->
      {#each [...cuts] as [key, cut] (key)}
        {@const a = at.get(cut.a)}
        {@const b = at.get(cut.b)}
        {#if a && b}
          {@const t = Math.min(1, Math.max(0, (clock - cut.started) / CUT_MS))}
          {#if !reducedMotion && t < 1}
            {@const mx = (a.x + b.x) / 2}
            {@const my = (a.y + b.y) / 2}
            <line class="snap" x1={a.x} y1={a.y} x2={a.x + (mx - a.x) * (1 - t)} y2={a.y + (my - a.y) * (1 - t)} stroke-opacity={1 - t} />
            <line class="snap" x1={b.x} y1={b.y} x2={b.x + (mx - b.x) * (1 - t)} y2={b.y + (my - b.y) * (1 - t)} stroke-opacity={1 - t} />
          {/if}
          <!-- The snap first, then the song: drawn at once, the cover hid the
               break it sits on. -->
          {#if songs.get(cut.trackId) && (reducedMotion || t >= CUT_COVER_AFTER)}
            {@render songAt(songs.get(cut.trackId), a, b, '👎 ')}
          {/if}
        {/if}
      {/each}

      {#each byDepth as person (person.id)}
        {@const node = at.get(person.id)}
        {#if node}
          {@const drawn = !!drawings[person.id]}
          {@const r = radiusOf(glowing.has(person.id)) + (drawn ? AVATAR_GROWTH : 0)}
          <!-- Scaled and faded by its depth: dot, glow and name shrink and dim
               together towards the back; and all of it by the room each
               person has on the wall. -->
          <g
            class="person"
            class:glow={glowing.has(person.id)}
            class:admin={ADMIN_ROLES.has(person.role)}
            class:away={person.away}
            transform="translate({node.x} {node.y}) scale({node.depth * fit})"
            style:opacity={fadeOf(node.depth) * (person.away ? AWAY_DIM : 1)}
          >
            <circle {r} fill={colorOf(crewOf.get(person.id))} />
            {#if drawn}
              <!-- Their own drawing on the dot, ringed in their crew's colour;
                   it draws itself in when it first appears or changes. -->
              {#key drawings[person.id]}
                <g transform="translate({-(r - 2)} {-(r - 2)})">
                  <Avatar userId={person.id} name={person.name} drawing={drawings[person.id]} px={2 * (r - 2)} animate />
                </g>
              {/key}
            {/if}
            {#if labelled.has(person.id)}
              {@const scale = nameScale(person.id)}
              {@const y = 12 + 10 * scale + (drawn ? AVATAR_GROWTH : 0)}
              {@const after = badgeText(person)}
              {@const before = labelText(person)}
              <!-- Twice: a wide halo in their crew's colour underneath, and on
                   top the letters in their own mark with a thin dark edge, so
                   the gradient stays readable on the glow. As big as they have
                   been busy. -->
              {#if crewOf.has(person.id)}
                <text class="halo" {y} style:font-size="{NAME_SIZE * scale}rem" style:stroke={colorOf(crewOf.get(person.id))}
                  >{#if before}<tspan class="badges" visibility="hidden">{before} </tspan>{/if}{person.name}{#if after}<tspan
                      class="badges"
                      visibility="hidden"> {after}</tspan
                    >{/if}</text
                >
              {/if}
              <!-- The badges smaller than the name and without its edge, so a
                   row of emoji never outweighs the name it belongs to. -->
              <text class="name" {y} style:font-size="{NAME_SIZE * scale}rem" style:fill="url(#mark-{person.id})"
                >{#if before}<tspan class="badges">{before} </tspan>{/if}{person.name}{#if after}<tspan class="badges">
                    {after}</tspan
                  >{/if}</text
              >
            {/if}
          </g>
        {/if}
      {/each}
    </svg>
  {/if}
</div>

<style>
  .sky {
    position: absolute;
    inset: 1.5rem;
  }

  svg {
    position: absolute;
    inset: 0;
    overflow: visible;
  }

  /* White across crews; how bright depends on the link's strength (stroke-opacity). */
  .link {
    stroke: rgb(255 255 255 / 60%);
    stroke-linecap: round;
    transition: stroke 0.6s;
  }

  .link.hot {
    stroke: rgb(29 185 84 / 70%);
  }

  .link.flash {
    stroke: rgb(255 255 255 / 85%);
    animation: flash 1s ease-in-out 3;
  }

  @keyframes flash {
    50% {
      stroke: var(--accent);
    }
  }

  .because text {
    fill: #fff;
    font-size: 1rem;
    font-style: italic;
    text-anchor: middle;
    paint-order: stroke;
    stroke: rgb(0 0 0 / 70%);
    stroke-width: 3px;
  }

  /* Emoji fonts have no italic, so the thumbs down stands upright before the title. */
  .because .thumb {
    font-style: normal;
  }

  /* A cut link's halves, snapping back to their dots. */
  .snap {
    stroke: #ff5a5a;
    stroke-width: 5px;
    stroke-linecap: round;
    filter: drop-shadow(0 0 6px #ff3b3b);
  }

  /* A link a downvote weakened but did not cut: a short red flicker. */
  .link.shudder {
    animation: shudder 0.8s ease-out;
  }

  @keyframes shudder {
    0%,
    40% {
      stroke: #ff5a5a;
    }
    20%,
    60% {
      stroke: rgb(255 90 90 / 40%);
    }
  }

  /* A thin light edge, so a dark cover still stands out from the wall. */
  .because .cover-edge {
    fill: none;
    stroke: rgb(255 255 255 / 70%);
    stroke-width: 1.5px;
  }

  .crew {
    transition: fill 2s;
    font-size: 1.3rem;
    font-weight: 700;
    font-style: italic;
    letter-spacing: 0.04em;
    text-anchor: middle;
    paint-order: stroke;
    stroke: rgb(0 0 0 / 60%);
    stroke-width: 3px;
  }

  .person text {
    fill: var(--fg);
    font-size: 1.05rem;
    text-anchor: middle;
    paint-order: stroke;
    stroke: rgb(0 0 0 / 60%);
    stroke-width: 3px;
  }

  .person.admin text {
    font-weight: 700;
  }

  /* The crew's colour as a neon glow behind the name. */
  .person text.halo {
    fill: none;
    stroke-opacity: 0.7;
    stroke-width: 7px;
    stroke-linejoin: round;
  }

  /* The letters themselves wear the mark; a thin dark edge keeps them apart from the glow. */
  .person text.name {
    stroke: rgb(0 0 0 / 70%);
    stroke-width: 1.5px;
  }

  .person text .badges {
    font-size: 0.7em;
    stroke: none;
    fill: #fff;
  }

  /* A new song's colours come in over two seconds, as the background's do. */
  .person circle {
    transition:
      r 0.6s,
      fill 2s;
  }

  /* Following the kick frame by frame: an easing would smear it. */
  .listening .person circle {
    transition: fill 2s;
  }

  /* Just left: still here with their links for a while, dimmed. */
  .person.away {
    opacity: 0.4;
    transition: opacity 0.6s;
  }

  .person.glow circle {
    filter: drop-shadow(0 0 6px var(--accent));
    animation: pulse 1.6s ease-in-out infinite;
  }

  .person.glow text {
    font-weight: 700;
  }

  @keyframes pulse {
    50% {
      filter: drop-shadow(0 0 12px var(--accent));
    }
  }


  @media (prefers-reduced-motion: reduce) {
    .link.flash,
    .person.glow circle {
      animation: none;
    }
  }
</style>
