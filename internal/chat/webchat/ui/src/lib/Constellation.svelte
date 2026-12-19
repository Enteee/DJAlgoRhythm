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
    crewLabelAt,
    edgeKey,
    newEdges,
    seedPosition,
    settle,
    SETTLED,
    step,
    turned,
  } from './constellation.js';
  import { BADGES, badgesOf, playingSupporters, presentAwards } from './taste.js';

  /**
   * @type {{
   *   people: Array<{id: string, name: string, role: string, away?: boolean}>,
   *   taste: {songs: Array<object>, edges: Array<object>, crews: Array<object>, awards: Array<object>} | null,
   *   playingTrackId?: string,
   * }}
   */
  let { people, taste, playingTrackId = '' } = $props();

  /** Above this many people only the ones that matter right now keep a name. */
  const LABEL_LIMIT = 40;
  /** How long a new link shows the song that made it. */
  const FLASH_MS = 4000;
  /** One slow turn of the whole map, so the wall never looks frozen. */
  const TURN_MS = 240_000;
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
  const edges = $derived((taste?.edges ?? []).filter((edge) => online.has(edge.a) && online.has(edge.b)));
  const crewOf = $derived.by(() => {
    const out = new Map();
    for (const crew of taste?.crews ?? []) {
      for (const member of crew.members) out.set(member, crew.id);
    }
    return out;
  });
  const glowing = $derived(playingSupporters(taste, playingTrackId));
  const awards = $derived(presentAwards(taste, online));
  // The same badges as the people list, after each name; the award line there
  // says what they mean.
  const badges = $derived(badgesOf(people, awards, glowing));

  /** A dot's name with its badges after it. */
  function labelOf(person) {
    return [person.name, ...(badges.get(person.id) ?? []).map((badge) => BADGES[badge])].join(' ');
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
        node = { id: person.id, ...seedPosition(person.id, width, height), vx: 0, vy: 0 };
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
  // goes on. None with reduced motion.
  let angle = $state(0);
  $effect(() => {
    if (reducedMotion) return;

    const start = performance.now();
    let request = 0;
    const turn = (now) => {
      angle = (((now - start) % TURN_MS) / TURN_MS) * 2 * Math.PI;
      request = requestAnimationFrame(turn);
    };
    request = requestAnimationFrame(turn);

    return () => cancelAnimationFrame(request);
  });

  // What the drawing reads, turned; `frame` is what makes it re-read after
  // a step of the layout.
  const drawn = $derived.by(() => {
    void frame;
    return [...sim.values()].map((node) => turned(node, angle, width, height));
  });
  const at = $derived(new Map(drawn.map((node) => [node.id, node])));
  const crewLabels = $derived(
    (taste?.crews ?? [])
      .filter((crew) => crew.name)
      .map((crew) => ({ crew, centre: crewLabelAt(drawn, crew.members) }))
      .filter((label) => label.centre),
  );
</script>

<div class="sky" bind:clientWidth={width} bind:clientHeight={height}>
  {#if width && height}
    <svg viewBox="0 0 {width} {height}" {width} {height} role="img" aria-hidden="true">
      {#each crewLabels as { crew, centre } (crew.id)}
        <text class="crew" x={centre.x} y={centre.y} fill={crewColor(crew.id)} transition:fade>{crew.name}</text>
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
            stroke-width={Math.min(1 + edge.weight, 5)}
          />
          {#if flash && songs.get(flash.trackId)}
            <text class="because" x={(a.x + b.x) / 2} y={(a.y + b.y) / 2 - 6} transition:fade>
              {songs.get(flash.trackId).title}
            </text>
          {/if}
        {/if}
      {/each}

      {#each people as person (person.id)}
        {@const node = at.get(person.id)}
        {#if node}
          <g
            class="person"
            class:glow={glowing.has(person.id)}
            class:admin={ADMIN_ROLES.has(person.role)}
            class:away={person.away}
            transform="translate({node.x} {node.y})"
          >
            <circle r={glowing.has(person.id) ? 10 : 7} fill={crewColor(crewOf.get(person.id))} />
            {#if labelled.has(person.id)}
              <text y="26">{labelOf(person)}</text>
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

  .link {
    stroke: rgb(255 255 255 / 22%);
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

  .because {
    fill: #fff;
    font-size: 1rem;
    font-style: italic;
    text-anchor: middle;
    paint-order: stroke;
    stroke: rgb(0 0 0 / 70%);
    stroke-width: 3px;
  }

  .crew {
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

  .person circle {
    transition: r 0.6s;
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
    fill: var(--accent);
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
