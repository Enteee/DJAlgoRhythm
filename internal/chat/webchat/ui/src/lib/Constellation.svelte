<script>
  // The taste constellation on the big screen: everyone online as a dot,
  // linked to whoever stood behind the same songs, drifting into crews the
  // AI names, with the people behind the playing song glowing; while a
  // requester's crew plays, only that crew.
  // It spans the whole screen behind the panels (see Screen.svelte); the
  // people list in the right column carries the awards. Read-only, like all
  // of the wall.
  import { untrack } from 'svelte';
  import {
    crewColor,
    crewColors,
    crewLabelAt,
    edgeKey,
    newEdges,
    seedPosition,
    settle,
    step,
    projected,
    dislikes,
    accentOf,
    reachOf,
    hash,
    fitScale,
  } from './constellation.js';
  import {
    activityOf,
    BADGES,
    badgesOf,
    centredCrew,
    dancePairs,
    newLikes,
    pairSong,
    crewMembership,
    playingRequester,
    playingSupporters,
    presentAwards,
  } from './taste.js';
  import { markOf } from './mark.js';
  import { onFrame } from './frame.js';
  import { createPainter, remPx } from './constellation/render.js';
  import { approach, easeInOut, Fader, flashColor, parseColor, shudderColor, toCss } from './constellation/paint.js';
  import { CYCLE_MS, oneAt } from './cycle.js';
  import { known, pronounOf, PRONOUNS } from './tags.js';
  import { kickLevel } from './visuals/kick.js';
  import { createGroove, danceAmount, poseOf, stepGroove } from './constellation/dance.js';
  import { BEAT_FLOOR, drive, easeEnergy } from './visuals/energy.js';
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
   *   energy?: number,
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
    energy = 0.7,
  } = $props();

  // The room's mood: how fast the couples roam and turn and how hard a kick
  // moves them. Read by the frame loop, not reactively, and eased in.
  let targetEnergy = 0.7;
  $effect(() => {
    targetEnergy = energy;
  });
  let currentEnergy = 0.7;
  // The dancers' own clock, running at the mood's pace: their paths are
  // functions of it, so a change of pace bends them instead of jumping.
  let danceClock = 0;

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
    return crewId ? (colors.get(crewId) ?? crewColor(crewId)) : dim;
  }

  // The page's own colours, read once: a canvas knows no CSS variables.
  const cssVar = (name, fallback) =>
    (typeof document !== 'undefined' && getComputedStyle(document.documentElement).getPropertyValue(name).trim()) || fallback;
  const dim = cssVar('--dim', '#9aa3b2');
  /** The page's accent, for a wall without a cover. */
  const pageAccent = parseColor(cssVar('--accent', '#1db954'));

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
  /**
   * While a requester's crew has the wall, a kick is a dance step too: half
   * the crew hops (px per frame, up) and steps towards or away from the
   * camera, the other half on the next kick, by their ID.
   */
  const KICK_HOP = 4;
  const KICK_STEP = 5;
  let beat = 0;
  /** How much bigger the playing song's requester is drawn on top of being close to the camera. */
  const REQUESTER_SCALE = 1.2;
  /** The smallest the requester is ever drawn, and how much bigger than the biggest anyone else. */
  const REQUESTER_MIN_SCALE = 1.3;
  const REQUESTER_LEAD = 1.25;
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

  /**
   * The room one name needs on the wall (px², about 200 by 200). While
   * everyone has that much, everyone has a name; in a crowd the names go to
   * the playing song's people, the award winners, whoever is nearest the
   * camera, and a group that takes turns (labelled).
   */
  const LABEL_AREA = 40_000;
  /** The fewest names drawn however small the wall. */
  const LABEL_MIN = 8;
  /** How long a name given for being near the camera stays, so names do not flicker as people turn past. */
  const LABEL_HOLD_MS = 2000;
  /** How often the turn-taking group of names changes. */
  const LABEL_ROTATE_MS = 8000;
  /** How long a name takes to fade in or out. */
  const LABEL_FADE_MS = 400;
  /**
   * Who has a name, and the back-to-front order people are drawn in, are
   * worked out this often rather than every frame: done every frame, the names
   * came and went as people turned past one another.
   */
  const SLOW_MS = 250;
  /** How long a crew's name or a song's card takes to fade in or out. */
  const FADE_MS = 400;
  /** The glow round the playing song's people pulses this often. */
  const PULSE_MS = 1600;
  /** CSS-like transitions: a dot's colour, its size, a link's colour, someone leaving. */
  const FILL_SECONDS = 2;
  const SIZE_SECONDS = 0.6;
  const LINK_SECONDS = 0.6;
  const AWAY_SECONDS = 0.6;
  /** How long a new link shows the song that made it. */
  const FLASH_MS = 4000;
  const ADMIN_ROLES = new Set(['owner', 'admin']);

  const reducedMotion =
    typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;

  let width = $state(0);
  let height = $state(0);

  // The simulation's own state is plain, not reactive: it changes sixty times
  // a second, and the frame loop below draws it straight onto the canvas.
  /** @type {Map<string, {id: string, x: number, y: number, vx: number, vy: number, crew?: string, glow?: boolean}>} */
  const sim = new Map();
  /** People off the wall for now (see wallPeople), with where they were. */
  const parked = new Map();

  const online = $derived(new Set(people.map((person) => person.id)));
  const songs = $derived(new Map((taste?.songs ?? []).map((song) => [song.trackId, song])));
  // The taste map's links between people on the wall, and a liked link while
  // its like is on (see visits) even if the map has none, so a visitor always
  // comes in on a line.
  const allEdges = $derived.by(() => {
    const out = (taste?.edges ?? []).filter((edge) => onWall.has(edge.a) && onWall.has(edge.b));
    const have = new Set(out.map((edge) => edgeKey(edge.a, edge.b)));
    for (const [key, like] of likeLinks) {
      if (!have.has(key) && onWall.has(like.a) && onWall.has(like.b)) out.push(like);
    }
    return out;
  });
  // What is drawn: the room's dance pairs (dancePairs, taste.js), one
  // partner each, the same pairs everyone's phone shows, those the wall has
  // both of. A new link while it flashes and a like for its visit are drawn
  // too, as passing lines (transient): they pull nobody and pair nobody, so
  // partners never change between the wall and the phones.
  const edges = $derived.by(() => {
    const pairs = dancePairs(taste, online).filter((edge) => onWall.has(edge.a) && onWall.has(edge.b));
    const paired = new Set(pairs.map((edge) => edgeKey(edge.a, edge.b)));
    const passing = allEdges
      .filter((edge) => !paired.has(edgeKey(edge.a, edge.b)))
      .filter((edge) => flashes.has(edgeKey(edge.a, edge.b)) || likeLinks.has(edgeKey(edge.a, edge.b)))
      .map((edge) => ({ ...edge, transient: true }));
    return [...pairs, ...passing];
  });
  // Only members tied by links to enough of their crew who are here wear it
  // (crewMembership): a crew held together by someone who left has no lines.
  const crewOf = $derived(crewMembership(taste, online));
  const glowing = $derived(playingSupporters(taste, playingTrackId));
  // Whoever asked for the playing song: held in the middle of the wall, with
  // a slight wobble, while everyone else moves around them.
  const requester = $derived(playingRequester(taste, playingTrackId));
  const awards = $derived(presentAwards(taste, online));
  // While a crew holds the middle (the playing song's requester has one), the
  // wall draws that crew alone: the requester and their crew-mates, nobody
  // else, no other names or links. Otherwise everyone. The people list does
  // the same (PeopleBadges.svelte).
  const centred = $derived(new Set(centredCrew(requester, crewOf)));
  // Someone off stage who liked a song of someone on it, or whose song
  // someone on it liked, comes on for a while (VISIT_MS) to show it.
  const wallPeople = $derived(
    centred.size ? people.filter((person) => centred.has(person.id) || visitors.has(person.id)) : people,
  );
  const onWall = $derived(new Set(wallPeople.map((person) => person.id)));

  // The music: the kick drum (held and fading, the same kickLevel the
  // background's looks use) and the mids, read from the same AudioLevels as
  // the background, which hands both the same reading per frame. Nothing
  // moves with reduced motion; without a real source the stand-in only
  // breathes, so the links breathe and nothing kicks. Plain variables: they
  // change every frame and only the canvas shows them.
  const listening = $derived(!!audio && playing && !reducedMotion);
  let kick = 0;
  let mid = 0;
  let bass = 0;
  let bassAverage = 0;
  let lastKick = -Infinity;
  // The dancing (constellation/dance.js): a beat that follows the kicks, the
  // kick for the steps at full strength (the mood scales how much everyone
  // dances, not whether a kick counts), and the highs for a shiver.
  const groove = createGroove();
  let danceKick = 0;
  let high = 0;
  /** How much more than everyone (danceAmount, by the mood's energy) the playing song's people dance. */
  const DANCE_GLOW = 2;
  /** How fast the shiver follows the highs. */
  const HIGH_FOLLOW = 0.3;

  /**
   * The kick through the physics: every dot gets a push away from the middle
   * of its crew (or of everyone without one), and the springs and the anchor
   * pull the graph back together. It breathes with the music and stays where
   * it is, so names stay readable.
   */
  function push(punch) {
    const nodes = [...sim.values()];
    if (nodes.length < 2) return;
    const dancing = nodes.some((node) => node.centre);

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

      const strength = KICK_PUSH * punch * (node.glow ? 2 : 1);
      node.vx += (dx / length) * strength;
      node.vy += (dy / length) * strength;
      node.vz = (node.vz ?? 0) + (dz / length) * strength;
      if (dancing && !node.centre && (hash(node.id) + beat) % 2 === 0) {
        node.vy -= KICK_HOP * punch;
        node.vz += (hash(node.id) % 4 < 2 ? 1 : -1) * (beat % 4 < 2 ? 1 : -1) * KICK_STEP * punch;
      }
    }
    if (dancing) beat++;

    wake();
  }


  // Everyone's dot, drawing and name at the size the room per person allows:
  // a big wall with a few guests draws them large, a crowd small enough not
  // to pile up (fitScale).
  const fit = $derived(fitScale(width, height, wallPeople.length));

  /** A dot's radius: its size, plus the bass and the kick, twice as much for the playing song's people. */
  function radiusOf(glows) {
    const music = BASS_SWELL * bass + KICK_SWELL * kick;

    return glows ? 10 + 2 * music : 7 + music;
  }
  // The same badges as the people list, after each name; the award line there
  // says what they mean.
  const badges = $derived(badgesOf(people, glowing));

  /** Counts up every CYCLE_MS: someone's emoji show one at a time. */
  let cycleStep = $state(0);
  $effect(() => {
    const timer = setInterval(() => (cycleStep += 1), CYCLE_MS);
    return () => clearInterval(timer);
  });

  /** Someone's labels, then their badges, after their name, one at a time. */
  function emojiText(person) {
    // Their pronouns stand before the name instead (pronounOf), never taking turns.
    const labels = known(person.tags).filter((label) => label.group !== PRONOUNS);
    const all = [...labels.map((label) => label.emoji), ...(badges.get(person.id) ?? []).map((badge) => BADGES[badge])];
    return oneAt(all, cycleStep, hash(person.id)) ?? '';
  }
  // Who has a name on the wall. Everyone, while the wall has room for all
  // their names; in a crowd, within that room: always the playing song's
  // people and its requester and the award winners; then, for half of what
  // is left, whoever is nearest the camera now (the turn brings everyone to
  // the front in time, and a name given so stays LABEL_HOLD_MS); and for the
  // rest a group that changes every LABEL_ROTATE_MS, so the back gets its
  // turn too. Worked out every SLOW_MS by the frame loop.
  const labelBudget = $derived(Math.max(LABEL_MIN, Math.floor((width * height) / LABEL_AREA)));
  /** @type {Map<string, number>} until when a name given for being near the camera stays */
  const heldUntil = new Map();
  /** @type {Set<string>} */
  let labelled = new Set();

  /** Who has a name now, given where everyone is. */
  function namesAt(now, at, w) {
    const { people, labelBudget, online, glowing, requester, awards } = w;
    if (people.length <= labelBudget) return online;

    const out = new Set(glowing);
    if (requester) out.add(requester);
    for (const award of awards) for (const id of award.userIds) out.add(id);

    const rest = people.filter((person) => !out.has(person.id));

    const near = Math.ceil(Math.max(0, labelBudget - out.size) / 2);
    const byNearness = [...rest].sort((a, b) => (at.get(b.id)?.depth ?? 0) - (at.get(a.id)?.depth ?? 0));
    for (const person of byNearness.slice(0, near)) heldUntil.set(person.id, now + LABEL_HOLD_MS);
    for (const person of rest) {
      if ((heldUntil.get(person.id) ?? 0) > now) out.add(person.id);
      else heldUntil.delete(person.id);
    }

    // The turn-taking group: a window over everyone else in a fixed order,
    // moved on each round, skipping those already named.
    const others = rest.filter((person) => !out.has(person.id)).sort((a, b) => (a.id < b.id ? -1 : 1));
    const group = Math.max(0, labelBudget - out.size);
    if (group && others.length) {
      const start = (Math.floor(now / LABEL_ROTATE_MS) * group) % others.length;
      for (let k = 0; k < Math.min(group, others.length); k++) out.add(others[(start + k) % others.length].id);
    }

    return out;
  }

  // Keep the simulation's nodes in step with who is here and what links them.
  $effect(() => {
    if (!width || !height) return;

    // Off the wall while a crew holds the middle: parked where they were, so
    // the room is as it was when the song ends. Gone for good only on leaving.
    for (const [id, node] of sim) {
      if (onWall.has(id)) continue;
      if (online.has(id)) parked.set(id, node);
      sim.delete(id);
    }
    for (const id of parked.keys()) {
      if (!online.has(id)) parked.delete(id);
    }

    for (const person of wallPeople) {
      let node = sim.get(person.id);
      if (!node) {
        node = parked.get(person.id) ?? { id: person.id, ...seedPosition(person.id, width, height), vx: 0, vy: 0, vz: 0 };
        parked.delete(person.id);
        sim.set(person.id, node);
      }
      node.crew = crewOf.get(person.id);
      node.glow = glowing.has(person.id);
      // Drawn towards the middle (constellation.js), not held there.
      node.centre = person.id === requester;
    }

    // A new link moves people too, not only a new person.
    void edges;
    untrack(wake);
  });

  /**
   * Settles the layout at once when nothing may move; otherwise the frame
   * loop steps it all the time anyway (the dancers roam).
   */
  function wake() {
    if (reducedMotion) settle([...sim.values()], edges.filter((edge) => !edge.transient), width, height);
  }

  // New links flash with the song that made them. The first map that
  // arrives is not news, so it draws without fireworks.
  /** @type {Map<string, {trackId: string, until: number}>} */
  let flashes = $state(new Map());
  /** @type {Array<{a: string, b: string, trackIds: string[]}> | null} */
  let previousEdges = null;

  // Likes. Every new upvote flashes the line between the two with the song's
  // cover, linked before or not; and while a crew has the stage, the one of
  // the two who is not on it comes on for VISIT_MS, then goes again.
  const VISIT_MS = 10_000;
  /** Visitors on the wall for a like, until when. */
  let visitors = $state(new Map());
  /** The liked links while their likes are on, so a visitor has a line. */
  let likeLinks = $state(new Map());
  /** The map the last likes were read against. */
  let likedTaste = null;

  $effect(() => {
    const current = taste;
    untrack(() => noticeLikes(current));
  });

  /** Flashes the new likes and brings on the visitors they call for. */
  function noticeLikes(current) {
    const likes = newLikes(likedTaste, current);
    likedTaste = current;
    if (!likes.length) return;

    const now = Date.now();
    const nextFlashes = new Map(flashes);
    const nextVisitors = new Map(visitors);
    const nextLinks = new Map(likeLinks);
    for (const { from, to, trackId } of likes) {
      if (!online.has(from) || !online.has(to)) continue;
      const fromOn = !centred.size || centred.has(from);
      const toOn = !centred.size || centred.has(to);
      if (!fromOn && !toOn) continue;
      const key = edgeKey(from, to);
      nextFlashes.set(key, { trackId, until: now + FLASH_MS });
      // A visitor's line carries the song's cover and title for as long as
      // they are on stage, not only while it flashes.
      nextLinks.set(key, { a: from, b: to, weight: 1, trackIds: [trackId], until: now + VISIT_MS, visit: !fromOn || !toOn });
      if (!fromOn) nextVisitors.set(from, now + VISIT_MS);
      if (!toOn) nextVisitors.set(to, now + VISIT_MS);
    }
    flashes = nextFlashes;
    visitors = nextVisitors;
    likeLinks = nextLinks;

    setTimeout(() => {
      const later = Date.now();
      flashes = new Map([...flashes].filter(([, flash]) => flash.until > later));
    }, FLASH_MS + 50);
    setTimeout(() => {
      const later = Date.now();
      visitors = new Map([...visitors].filter(([, until]) => until > later));
      likeLinks = new Map([...likeLinks].filter(([, link]) => link.until > later));
    }, VISIT_MS + 50);
  }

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

  /**
   * How visible something at this depth is: whole on the near side, fading
   * towards the back, never below FADE_FLOOR so nobody vanishes.
   */
  function fadeOf(depth) {
    return Math.min(1, Math.max(FADE_FLOOR, FADE_MIDDLE + (depth - 1) * FADE_PER_DEPTH));
  }

  // ---- What the frame loop reads, gathered whenever it changes. Reading
  // reactive values sixty times a second, a few hundred per frame, cost more
  // than drawing; this runs only when presence, the taste map, a flash, a cut,
  // someone's drawing or the emoji turn change.
  /** @type {any} */
  let world = null;
  /** A drawing as plain data with its content as a key, copied once per drawing. */
  const plainDrawings = new WeakMap();
  function plainDrawing(doc) {
    let plain = plainDrawings.get(doc);
    if (!plain) {
      const copy = $state.snapshot(doc);
      plain = { doc: copy, json: JSON.stringify(copy) };
      plainDrawings.set(doc, plain);
    }
    return plain;
  }
  $effect(() => {
    const info = new Map();
    for (const person of wallPeople) {
      const crew = crewOf.get(person.id);
      const mark = markOf(person.id);
      const doc = drawings[person.id];
      info.set(person.id, {
        fill: colorOf(crew),
        halo: crew ? colorOf(crew) : null,
        glows: glowing.has(person.id),
        weight: ADMIN_ROLES.has(person.role) || glowing.has(person.id) ? 700 : 400,
        nameScale: nameScale(person.id),
        // Everything after the name, one at a time: their labels, then a
        // badge (no award emoji; the people list's award line has those).
        before: pronounOf(person.tags)?.emoji ?? '',
        after: emojiText(person),
        mark,
        drawing: doc ? plainDrawing(doc) : null,
      });
    }
    world = {
      people: wallPeople.map((person) => ({ id: person.id, name: person.name, role: person.role, away: !!person.away })),
      online: new Set(onWall),
      info,
      edges: edges.map((edge) => ({
        a: edge.a,
        b: edge.b,
        weight: edge.weight,
        key: edgeKey(edge.a, edge.b),
        transient: !!edge.transient,
        hot: glowing.has(edge.a) && glowing.has(edge.b),
        crewColour: crewLinkColor(edge),
        // While a crew has the stage, every pair's line carries the song most
        // their own (pairSong: the fewest supporters of those they share).
        // The whole room would be all cards.
        song: centred.size ? pairSong(edge.trackIds, songs, edgeKey(edge.a, edge.b), hash) : null,
      })),
      // What the physics pulls on: the pairs alone, never a passing line.
      pairs: edges.filter((edge) => !edge.transient).map((edge) => ({ a: edge.a, b: edge.b, weight: edge.weight })),
      requester,
      glowing: new Set(glowing),
      awards: awards.map((award) => ({ userIds: [...award.userIds] })),
      fit,
      labelBudget,
      // Not the crew the wall centres on, the requester's: the people list
      // names it, in its colour, above its members.
      crews: (taste?.crews ?? [])
        .filter((crew) => crew.name && !(requester && crew.id === crewOf.get(requester)))
        .map((crew) => ({
          id: crew.id,
          name: crew.name,
          color: colorOf(crew.id),
          members: crew.members.filter((id) => crewOf.get(id) === crew.id),
        })),
      songs: new Map([...songs].map(([id, song]) => [id, { title: song.title, artPath: song.artPath }])),
      flashes: new Map(flashes),
      visits: new Map([...likeLinks].filter(([, link]) => link.visit).map(([key, link]) => [key, link.trackIds[0]])),
      cuts: new Map(cuts),
      shudders: new Map(shudders),
      listening,
      audio,
      playing,
      // The cover's accent, for the playing song's links, the glow and a new
      // link's flash: the app's own green clashed with every cover.
      accent: palette ? [...accentOf(palette), 1] : pageAccent,
    };
  });

  // ---- The frame loop: everything that moves, drawn straight to the canvas.

  /** @type {HTMLCanvasElement | undefined} */
  let canvas = $state();
  /** The slow turn (with music it follows the music: busier passages turn it faster, every kick nudges it). */
  const angle = 0;
  /** Back to front, every SLOW_MS. */
  let order = [];
  let orderedFor = null;
  let lastSlow = -Infinity;
  // Where each dot's transitions are: its colour, its size, someone leaving,
  // a link's colour, and when someone's drawing started drawing itself in.
  /** @type {Map<string, number[]>} */
  const fills = new Map();
  /** @type {Map<string, number>} */
  const radii = new Map();
  /** @type {Map<string, number>} */
  const leaving = new Map();
  /** @type {Map<string, number[]>} */
  const linkColors = new Map();
  /** @type {Map<string, {drawing: object, started: number | null, key: string}>} */
  const drawIns = new Map();
  /** A drawing's own key for its sprite, by its content. */
  const drawingKeys = new Map();
  let drawingCount = 0;
  const nameFades = new Fader(reducedMotion ? 0 : LABEL_FADE_MS);
  const crewFades = new Fader(reducedMotion ? 0 : FADE_MS);
  const cardFades = new Fader(reducedMotion ? 0 : FADE_MS);
  const parsed = new Map();
  /** A CSS colour as [r, g, b, a], parsed once. */
  const colour = (css) => {
    let value = parsed.get(css);
    if (!value) {
      value = parseColor(css);
      parsed.set(css, value);
    }
    return value;
  };

  /** Moves a remembered value towards target, starting there the first time. */
  function towards(map, key, target, k) {
    const current = map.get(key);
    if (current === undefined) {
      map.set(key, Array.isArray(target) ? [...target] : target);
      return map.get(key);
    }
    if (Array.isArray(target)) {
      for (let i = 0; i < 4; i++) current[i] += (target[i] - current[i]) * k;
      return current;
    }
    const next = current + (target - current) * k;
    map.set(key, next);
    return next;
  }

  /**
   * Someone's drawing for the canvas, and when it started drawing itself in:
   * when it first appears, or when they draw a new one (by its content, so
   * the same drawing sent again does not draw itself in again).
   */
  function drawingFor(id, drawing, now) {
    if (!drawing) {
      drawIns.delete(id);
      return null;
    }
    let entry = drawIns.get(id);
    if (!entry || entry.json !== drawing.json) {
      let key = drawingKeys.get(drawing.json);
      if (!key) {
        key = `d${++drawingCount}`;
        drawingKeys.set(drawing.json, key);
      }
      entry = { drawing: drawing.doc, json: drawing.json, key, started: reducedMotion ? null : now };
      drawIns.set(id, entry);
    }
    return entry;
  }

  /** Everything at once, every frame. */
  function frameTick(now, painter, last) {
    const dtMs = Math.min(100, now - last.at);
    last.at = now;
    const dt = dtMs / 1000;
    const w = world;
    const accent = w?.accent ?? pageAccent;
    if (!width || !height || !w) return;

    currentEnergy = easeEnergy(currentEnergy, targetEnergy, dt);
    const { pace, punch } = drive(currentEnergy);
    const danceLevel = danceAmount(currentEnergy);
    danceClock = (danceClock || now) + dtMs * pace;

    // The music.
    if (w.listening) {
      const levels = w.audio.levels(now, w.playing);
      const hit =
        levels.beat ||
        (levels.bass > bassAverage * KICK_RATIO && levels.bass > KICK_FLOOR && now - lastKick > KICK_COOLDOWN_MS);
      bassAverage += (levels.bass - bassAverage) * KICK_AVERAGE_FOLLOW;
      if (hit) lastKick = now;
      kick = kickLevel(kick, hit ? punch : 0, dt);
      danceKick = kickLevel(danceKick, hit ? 1 : 0, dt);
      high += (levels.high - high) * HIGH_FOLLOW;
      stepGroove(groove, now, dtMs, hit);
      mid += (levels.mid - mid) * MID_FOLLOW;
      // Squared, so the loud moments stand out from a bass that is always there.
      bass = levels.bass * levels.bass;
      if (hit && punch >= BEAT_FLOOR) push(punch);
    } else {
      kick = 0;
      mid = 0;
      bass = 0;
      danceKick = 0;
      high = 0;
      stepGroove(groove, now, dtMs * pace, false);
    }
    const music = { kick: danceKick, bass, high, now };

    // The wall no longer turns as a whole: everyone moving round together
    // was the dull part. The dancers roam on their own (roam, constellation.js),
    // so the layout runs all the time, at angle 0.
    if (reducedMotion && now - lastSlow < SLOW_MS) {
      // Nothing moves: a still picture, kept up to date a few times a second.
      return;
    }

    const nodes = [...sim.values()];
    if (!reducedMotion) step(nodes, w.pairs, width, height, angle, danceClock);

    // Turned in 3D, everyone where the physics has them: the requester too,
    // found by being the biggest, not by being held in the middle.
    const zoom = 1 + CAMERA_KICK * kick;
    const reach = reachOf(nodes, width, height);
    const shown = nodes.map((node) => projected(node, angle, width, height, zoom, reach));
    const at = new Map(shown.map((point) => [point.id, point]));

    // The requester is always the biggest on the wall.
    const { requester, fit } = w;
    let biggest = 0;
    for (const point of shown) if (point.id !== requester) biggest = Math.max(biggest, point.depth * fit);
    const requesterScale = Math.max(
      (at.get(requester)?.depth ?? 1) * fit * REQUESTER_SCALE,
      REQUESTER_MIN_SCALE,
      biggest * REQUESTER_LEAD,
    );

    // Everyone's dance (constellation/dance.js), and their hops and steps
    // moving the point they are drawn at, so the links, names and cards
    // follow the dancer instead of the spot the physics has them on.
    const poses = new Map();
    if (!reducedMotion) {
      for (const point of shown) {
        const glows = w.info.get(point.id)?.glows;
        const pose = poseOf(hash(point.id), groove.beats, music, danceLevel * (glows ? DANCE_GLOW : 1));
        const scale = point.id === requester ? requesterScale : point.depth * fit;
        point.x += pose.dx * scale;
        point.y += pose.dy * scale;
        poses.set(point.id, pose);
      }
    }

    if (now - lastSlow >= SLOW_MS || orderedFor !== w) {
      lastSlow = now;
      orderedFor = w;
      labelled = namesAt(now, at, w);
      order = [...w.people].sort((a, b) => (at.get(a.id)?.depth ?? 0) - (at.get(b.id)?.depth ?? 0));
    }

    const inset = 1.5 * remPx();
    const opacity = w.listening ? 0.35 + 0.65 * Math.min(1, mid * 1.5) : 1;
    const clockMs = Date.now();

    // Crew names, at the middle of their people; a colour change cross-fades.
    const crewsNow = new Map();
    for (const crew of w.crews) {
      const centre = crewLabelAt(shown, crew.members);
      if (centre) {
        crewsNow.set(`${crew.id}:${crew.name}:${crew.color}`, { text: crew.name, x: centre.x, y: centre.y, color: crew.color });
      }
    }
    const crewLabels = crewFades.update(crewsNow, dtMs).map(({ item, alpha }) => ({ ...item, alpha }));

    // Links and the cards of the songs that made the new ones.
    const linkK = approach(dt, LINK_SECONDS);
    const cardsNow = new Map();
    const links = [];
    for (const edge of w.edges) {
      const a = at.get(edge.a);
      const b = at.get(edge.b);
      if (!a || !b) continue;
      const { key, hot, crewColour } = edge;
      const flash = w.flashes.get(key);
      // All from the cover: the playing song's links in its accent, the rest
      // in their crew's colour (the cover's too), and a link across crews in
      // the accent, fainter.
      const target = hot
        ? [...accent.slice(0, 3), 0.75]
        : flash
          ? [255, 255, 255, 0.85]
          : crewColour
            ? colour(crewColour)
            : [...accent.slice(0, 3), 0.45];
      const base = towards(linkColors, key, target, linkK);
      const until = w.shudders.get(key);
      const shudder = until && !reducedMotion ? shudderColor(base, now - (until - SHUDDER_MS)) : null;
      const color = shudder ?? (flash && !reducedMotion ? flashColor(base, accent, clockMs - (flash.until - FLASH_MS)) : base);
      const depth = (a.depth + b.depth) / 2;
      links.push({
        key,
        x1: a.x,
        y1: a.y,
        x2: b.x,
        y2: b.y,
        width: linkWidth(edge.weight, depth) + (hot ? 2 * kick : 0),
        alpha: opacity * linkStrength(edge.weight) * fadeOf(depth),
        color,
      });
      const trackId = flash?.trackId ?? w.visits.get(key) ?? edge.song;
      const song = trackId && w.songs.get(trackId);
      if (song) {
        cardsNow.set(key, { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2, scale: depth, title: song.title, artPath: song.artPath, prefix: '' });
      }
    }

    // Cut links snapping back, with the song that cut them.
    const cutsNow = [];
    for (const [key, cut] of w.cuts) {
      const a = at.get(cut.a);
      const b = at.get(cut.b);
      if (!a || !b) continue;
      const t = Math.min(1, Math.max(0, (now - cut.started) / CUT_MS));
      const mx = (a.x + b.x) / 2;
      const my = (a.y + b.y) / 2;
      const snap =
        !reducedMotion && t < 1
          ? {
              alpha: 1 - t,
              lines: [
                [a.x, a.y, a.x + (mx - a.x) * (1 - t), a.y + (my - a.y) * (1 - t)],
                [b.x, b.y, b.x + (mx - b.x) * (1 - t), b.y + (my - b.y) * (1 - t)],
              ],
            }
          : null;
      cutsNow.push({ key: `cut:${key}`, snap });
      const song = w.songs.get(cut.trackId);
      if (song && (reducedMotion || t >= CUT_COVER_AFTER)) {
        cardsNow.set(`cut:${key}`, {
          x: mx,
          y: my,
          scale: (a.depth + b.depth) / 2,
          title: song.title,
          artPath: song.artPath,
          prefix: '👎 ',
        });
      }
    }
    const cards = new Map(cardFades.update(cardsNow, dtMs).map(({ key, item, alpha }) => [key, { ...item, alpha }]));
    for (const link of links) {
      link.card = cards.get(link.key) ?? null;
      cards.delete(link.key);
    }
    for (const cut of cutsNow) {
      cut.card = cards.get(cut.key) ?? null;
      cards.delete(cut.key);
    }
    // Cards whose link has just gone still fade out, last.
    for (const card of cards.values()) cutsNow.push({ snap: null, card });

    // People, back to front, and their names.
    const namesNow = new Map();
    const fillK = approach(dt, FILL_SECONDS);
    const sizeK = w.listening ? 1 : approach(dt, SIZE_SECONDS);
    const awayK = approach(dt, AWAY_SECONDS);
    const pulse = reducedMotion ? 0 : easeInOut(1 - Math.abs(((now % PULSE_MS) / PULSE_MS) * 2 - 1));
    const peopleNow = [];
    const named = new Map();
    for (const person of order) {
      const point = at.get(person.id);
      const info = w.info.get(person.id);
      if (!point || !info) continue;
      const glows = info.glows;
      const avatar = drawingFor(person.id, info.drawing, now);
      const r = towards(radii, person.id, radiusOf(glows) + (avatar ? AVATAR_GROWTH : 0), sizeK);
      const fill = towards(fills, person.id, colour(info.fill), fillK);
      const away = towards(leaving, person.id, person.away ? AWAY_DIM : 1, awayK);
      const scale = person.id === requester ? requesterScale : point.depth * fit;
      const entry = {
        id: person.id,
        name: person.name,
        x: point.x,
        y: point.y,
        scale,
        alpha: fadeOf(point.depth) * away,
        r,
        fill: toCss(fill),
        glow: glows ? pulse : null,
        pose: poses.get(person.id) ?? null,
        avatar,
        label: null,
      };
      peopleNow.push(entry);

      if (labelled.has(person.id)) {
        const size = NAME_SIZE * info.nameScale * remPx();
        const { before, after, halo, weight, mark } = info;
        namesNow.set(person.id, {
          key: `${person.id}|${person.name}|${before}|${after}|${halo}|${weight}|${size}`,
          name: person.name,
          before,
          after,
          halo,
          weight,
          size,
          from: mark.from,
          to: mark.to,
          angle: mark.angle - 90,
          y: 12 + 10 * info.nameScale + (avatar ? AVATAR_GROWTH : 0),
        });
      }
      named.set(person.id, entry);
    }
    for (const { key, item, alpha } of nameFades.update(namesNow, dtMs)) {
      const entry = named.get(key);
      if (entry) entry.label = { ...item, alpha };
    }

    painter.draw({ inset, now, accent: toCss(accent), crewLabels, links, cuts: cutsNow, people: peopleNow });
  }

  $effect(() => {
    if (!canvas) return undefined;
    const painter = createPainter(canvas);
    const resize = () => painter.resize(window.innerWidth, window.innerHeight, window.devicePixelRatio);
    resize();
    window.addEventListener('resize', resize);
    const last = { at: performance.now() };
    const stop = onFrame((now) => frameTick(now, painter, last));
    return () => {
      stop();
      window.removeEventListener('resize', resize);
    };
  });
</script>

<div class="sky" bind:clientWidth={width} bind:clientHeight={height}></div>
<canvas class="graph" bind:this={canvas} aria-hidden="true"></canvas>

<style>
  /* Measures the room the graph lays itself out in; the canvas covers the
     whole screen, so dots near the edge can still spill past it, as they did. */
  .sky {
    position: absolute;
    inset: 1.5rem;
    pointer-events: none;
  }

  .graph {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    pointer-events: none;
  }
</style>
