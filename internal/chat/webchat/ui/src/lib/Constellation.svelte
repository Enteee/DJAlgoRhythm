<script>
  // The taste constellation on the big screen: everyone online as a dot,
  // linked to whoever stood behind the same songs, drifting into crews the
  // AI names, with the people behind the playing song glowing in the middle
  // and a ticker of small awards underneath. Read-only, like all of the wall.
  import { untrack } from 'svelte';
  import { fade } from 'svelte/transition';
  import { t } from './i18n.svelte.js';
  import { crewLabelAt, edgeKey, hash, newEdges, seedPosition, settle, SETTLED, step } from './constellation.js';

  /**
   * @type {{
   *   people: Array<{id: string, name: string, role: string}>,
   *   taste: {songs: Array<object>, edges: Array<object>, crews: Array<object>, awards: Array<object>} | null,
   *   playingTrackId?: string,
   * }}
   */
  let { people, taste, playingTrackId = '' } = $props();

  /** Above this many people only the ones that matter right now keep a name. */
  const LABEL_LIMIT = 24;
  /** How long a new link shows the song that made it. */
  const FLASH_MS = 4000;
  /** How long each award stays up. */
  const AWARD_MS = 8000;
  const CROSSFADE_MS = 600;
  const ADMIN_ROLES = new Set(['owner', 'admin']);
  /** Crew colors: distinct on a dark wall, all well away from the accent green. */
  const CREW_HUES = [330, 205, 40, 275, 10, 230, 300, 55];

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
  const names = $derived(new Map(people.map((person) => [person.id, person.name])));
  const songs = $derived(new Map((taste?.songs ?? []).map((song) => [song.trackId, song])));
  const edges = $derived((taste?.edges ?? []).filter((edge) => online.has(edge.a) && online.has(edge.b)));
  const crewOf = $derived.by(() => {
    const out = new Map();
    for (const crew of taste?.crews ?? []) {
      for (const member of crew.members) out.set(member, crew.id);
    }
    return out;
  });
  // The latest song with this track ID: a song requested twice counts its
  // most recent supporters.
  const glowing = $derived.by(() => {
    const matches = (taste?.songs ?? []).filter((song) => song.trackId === playingTrackId);
    return new Set(matches.at(-1)?.supporters ?? []);
  });
  const awards = $derived(
    (taste?.awards ?? []).filter((award) => award.userIds.every((id) => online.has(id))),
  );
  const labelled = $derived.by(() => {
    if (people.length <= LABEL_LIMIT) return online;
    const out = new Set(glowing);
    for (const award of awards) for (const id of award.userIds) out.add(id);
    return out;
  });

  /** A crew's color, decided by its ID so it keeps it while it lasts. */
  function crewColor(crewId) {
    return crewId ? `hsl(${CREW_HUES[hash(crewId) % CREW_HUES.length]} 75% 65%)` : 'var(--dim)';
  }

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

  // The awards take turns.
  let awardIndex = $state(0);
  $effect(() => {
    if (awards.length < 2) return;
    const timer = setInterval(() => (awardIndex = (awardIndex + 1) % awards.length), AWARD_MS);
    return () => clearInterval(timer);
  });
  const award = $derived(awards.length ? awards[awardIndex % awards.length] : null);

  /** One award as a line of text in the screen's current language. */
  function awardText(item) {
    const [first, second] = item.userIds.map((id) => names.get(id) ?? '');
    const title = songs.get(item.trackId)?.title ?? '';
    switch (item.kind) {
      case 'twins':
        return t('screen.awardTwins', { a: first, b: second, count: item.count });
      case 'bridge':
        return t('screen.awardBridge', { name: first, count: item.count });
      case 'trendsetter':
        return t('screen.awardTrendsetter', { name: first, title, count: item.count });
      default:
        return '';
    }
  }

  // What the drawing reads; `frame` is what makes it re-read after a step.
  const drawn = $derived.by(() => {
    void frame;
    return [...sim.values()].map((node) => ({ ...node }));
  });
  const at = $derived(new Map(drawn.map((node) => [node.id, node])));
  const crewLabels = $derived(
    (taste?.crews ?? [])
      .filter((crew) => crew.name)
      .map((crew) => ({ crew, centre: crewLabelAt(drawn, crew.members) }))
      .filter((label) => label.centre),
  );
</script>

<section class="constellation" aria-label={t('screen.online', { count: people.length })}>
  <strong>{t('screen.online', { count: people.length })}</strong>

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
              transform="translate({node.x} {node.y})"
            >
              <circle r={glowing.has(person.id) ? 7 : 5} fill={crewColor(crewOf.get(person.id))} />
              {#if labelled.has(person.id)}
                <text y="18">{person.name}</text>
              {/if}
            </g>
          {/if}
        {/each}
      </svg>
    {/if}
  </div>

  {#if award}
    <div class="awards">
      {#key `${award.kind}:${award.userIds.join(',')}:${award.count}`}
        <p in:fade={{ duration: CROSSFADE_MS }}>{awardText(award)}</p>
      {/key}
    </div>
  {/if}
</section>

<style>
  .constellation {
    padding: 1rem;
    border-radius: var(--radius);
    background: var(--veil);
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    flex: 1;
    /* Enough for a few names; the big screen's right column gives it whatever
       the QR code leaves, which on a 720p beamer is not much. */
    min-height: 9rem;
    overflow: hidden;
  }

  strong {
    color: var(--accent);
  }

  .sky {
    flex: 1;
    min-height: 0;
    position: relative;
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
    font-size: 0.75rem;
    font-style: italic;
    text-anchor: middle;
    paint-order: stroke;
    stroke: rgb(0 0 0 / 70%);
    stroke-width: 3px;
  }

  .crew {
    font-size: 0.85rem;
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
    font-size: 0.8rem;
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

  .awards {
    min-height: 1.4em;
    font-size: 0.9rem;
    text-align: center;
    color: var(--dim);
  }

  .awards p {
    margin: 0;
  }

  @media (prefers-reduced-motion: reduce) {
    .link.flash,
    .person.glow circle {
      animation: none;
    }
  }
</style>
