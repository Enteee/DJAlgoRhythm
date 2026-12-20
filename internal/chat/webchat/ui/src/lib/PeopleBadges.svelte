<script>
  // Who is here, on the big screen: a chip per person with their crew's
  // color and badges for what the room has noticed about them (admin, behind
  // the playing song, trendsetter, taste twins, the bridge, top upvoter, top
  // downvoter). The awards ticker underneath says the same in words, so it
  // doubles as the legend. Read-only, like all of the wall.
  import { tick } from 'svelte';
  import { fade } from 'svelte/transition';
  import { hash } from './constellation.js';
  import { capacityFrom, CYCLE_MS, fillShown, oneAt, swapSome } from './cycle.js';
  import { known } from './tags.js';
  import { t } from './i18n.svelte.js';
  import { crewColor, crewColors } from './constellation.js';
  import { FALLBACK_PALETTE } from './visuals/palette.js';
  import { awardText, BADGES, badgesOf, crewMembership, playingSupporters, presentAwards } from './taste.js';

  /**
   * @type {{
   *   people: Array<{id: string, name: string, role: string, away?: boolean}>,
   *   taste: {songs: Array<object>, crews: Array<object>, awards: Array<object>} | null,
   *   playingTrackId?: string,
   *   palette?: number[][] | null,
   * }}
   */
  let { people, taste, playingTrackId = '', palette = null } = $props();

  // The same colours as the constellation: the cover's, one per crew.
  const colors = $derived(crewColors((taste?.crews ?? []).map((crew) => crew.id), palette ?? FALLBACK_PALETTE));

  /** With more people than fit, how often some of them make way for others, and how many. */
  const TURN_MS = 6000;
  const TURN_SWAPS = 3;
  /** How long each award stays up. */
  const AWARD_MS = 8000;
  const CROSSFADE_MS = 600;
  const ADMIN_ROLES = new Set(['owner', 'admin']);

  const online = $derived(new Set(people.map((person) => person.id)));
  // Who just left stays listed for a while, dimmed (the server's presence
  // grace), but only who is connected counts as online.
  const here = $derived(people.filter((person) => !person.away).length);
  const names = $derived(new Map(people.map((person) => [person.id, person.name])));
  const songs = $derived(new Map((taste?.songs ?? []).map((song) => [song.trackId, song])));
  const awards = $derived(presentAwards(taste, online));
  const badges = $derived(badgesOf(people, awards, playingSupporters(taste, playingTrackId)));
  // The same as the constellation: a crew's colour only for who is tied to it here.
  const crewOf = $derived(crewMembership(taste, online));
  // Whoever has a badge is worth showing before whoever has none, so the
  // "+N more" never hides the trendsetter at first.
  const ranked = $derived(
    [...people].sort(
      (a, b) => Number((badges.get(b.id) ?? []).length > 0) - Number((badges.get(a.id) ?? []).length > 0),
    ),
  );
  // When not everyone fits, everyone still gets their turn: every TURN_MS a
  // few on screen, picked at random, make way for a few who were not. The
  // list keeps its order; only the swapped names change.
  let visible = $state([]);
  const shownIds = $derived(
    fillShown(
      visible,
      ranked.map((person) => person.id),
      capacity,
    ),
  );
  const shown = $derived(ranked.filter((person) => shownIds.includes(person.id)));
  $effect(() => {
    if (people.length <= capacity) return;
    const timer = setInterval(() => {
      visible = swapSome(
        shownIds,
        ranked.map((person) => person.id),
        TURN_SWAPS,
      );
    }, TURN_MS);
    return () => clearInterval(timer);
  });

  // How many names fit is measured, not guessed: an invisible copy of the
  // list holds everyone, laid out at the list's own width, and the list
  // shows as many as fit in the height the column has left under the code.
  // It is measured again when the column changes size or people come or go.
  /** As many as fit; until measured, everyone. */
  let capacity = $state(Infinity);
  /** @type {HTMLElement | undefined} */
  let list = $state();
  /** @type {HTMLElement | undefined} */
  let measure = $state();
  let available = $state(0);

  $effect(() => {
    if (!list) return undefined;
    const observer = new ResizeObserver(() => (available = list.clientHeight));
    observer.observe(list);
    return () => observer.disconnect();
  });

  $effect(() => {
    void ranked;
    if (!measure || !available) return;
    tick().then(() => {
      if (!measure) return;
      const bottoms = [...measure.children].map((chip) => chip.offsetTop + chip.offsetHeight);
      capacity = capacityFrom(bottoms, available);
    });
  });

  // The awards take turns.
  let awardIndex = $state(0);
  $effect(() => {
    if (awards.length < 2) return;
    const timer = setInterval(() => (awardIndex = (awardIndex + 1) % awards.length), AWARD_MS);
    return () => clearInterval(timer);
  });
  const award = $derived(awards.length ? awards[awardIndex % awards.length] : null);

  // Someone's emoji one at a time, like the constellation: the label they
  // picked before their name, a badge the room gave them after it.
  let cycleStep = $state(0);
  $effect(() => {
    const timer = setInterval(() => (cycleStep += 1), CYCLE_MS);
    return () => clearInterval(timer);
  });
</script>

{#snippet chip(person, label, badge)}
  {#if crewOf.has(person.id)}
    <span class="crew" style:background={colors.get(crewOf.get(person.id)) ?? crewColor(crewOf.get(person.id))} aria-hidden="true"
    ></span>
  {/if}
  {#if label}
    <span class="badge" title={t(`tag.${label.code}`)} aria-label={t(`tag.${label.code}`)}>{label.emoji}</span>
  {/if}
  <span class="name">{person.name}</span>
  {#if badge}
    <span class="badge" title={t(`screen.badge.${badge}`)} aria-label={t(`screen.badge.${badge}`)}>{BADGES[badge]}</span>
  {/if}
{/snippet}

<section class="people" aria-label={t('screen.online', { count: here })}>
  <strong>{t('screen.online', { count: here })}</strong>
  {#if award}
    <div class="awards">
      {#key `${award.kind}:${award.userIds.join(',')}:${award.count}`}
        <!-- Under the heading, above the names it explains. The award's own
             badge in front, so the line is the legend for the emoji next to
             the names here and in the constellation. -->
        <p in:fade={{ duration: CROSSFADE_MS }}>
          {#if BADGES[award.kind]}<span class="badge" aria-hidden="true">{BADGES[award.kind]}</span>{/if}
          {awardText(award, names, songs, t)}
        </p>
      {/key}
    </div>
  {/if}
  <div class="list" bind:this={list}>
    <ul>
      {#each shown as person (person.id)}
        <li class:admin={ADMIN_ROLES.has(person.role)} class:away={person.away} in:fade={{ duration: CROSSFADE_MS }}>
          {@render chip(
            person,
            oneAt(known(person.tags), cycleStep, hash(person.id)),
            oneAt(badges.get(person.id) ?? [], cycleStep, hash(person.id)),
          )}
        </li>
      {/each}
      {#if people.length > shown.length}
        <li class="more">{t('screen.onlineMore', { count: people.length - shown.length })}</li>
      {/if}
    </ul>
    <!-- The measuring copy: everyone, in order, never seen. Each chip holds
         a label and a badge if its person has any, so the count does not
         change every time the emoji turn. -->
    <ul class="measure" aria-hidden="true" bind:this={measure}>
      {#each ranked as person (person.id)}
        <li>{@render chip(person, known(person.tags)[0], (badges.get(person.id) ?? [])[0])}</li>
      {/each}
    </ul>
  </div>
</section>

<style>
  /* No veil: each name is a chip of its own, and the constellation shows
     around them. The heading and the award line sit on the open background
     and bring their own shadow. */
  .people {
    /* Whatever height the column has left under the code is the list's. */
    flex: 1 1 0;
    padding: 1rem;
    text-shadow: 0 0.1rem 0.6rem rgb(0 0 0 / 70%);
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    min-height: 0;
    overflow: hidden;
  }

  strong {
    color: var(--accent);
  }

  .list {
    position: relative;
    flex: 1 1 auto;
    min-height: 1.8rem;
    overflow: hidden;
  }

  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-wrap: wrap;
    align-content: flex-start;
    gap: 0.35rem;
  }

  .measure {
    position: absolute;
    inset: 0 0 auto 0;
    visibility: hidden;
    pointer-events: none;
  }

  li {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    background: var(--panel-raised);
    border-radius: 999px;
    padding: 0.1rem 0.6rem;
    font-size: 0.9rem;
  }

  li.away {
    opacity: 0.45;
  }

  li.admin .name {
    color: var(--accent);
  }

  li.more {
    color: var(--dim);
  }

  .crew {
    transition: background 2s;
    width: 0.55rem;
    height: 0.55rem;
    border-radius: 50%;
    flex: none;
  }

  .badge {
    font-size: 0.85rem;
    line-height: 1;
  }

  .awards {
    min-height: 1.4em;
    font-size: 0.9rem;
    color: var(--dim);
  }

  .awards p {
    margin: 0;
  }
</style>
