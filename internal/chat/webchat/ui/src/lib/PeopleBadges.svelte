<script>
  // Who is here, on the big screen: a chip per person with their crew's
  // color, their name, and after it their labels and badges (admin, behind
  // the playing song) in turn. The awards (trendsetter, taste twins, the
  // bridge, top upvoter, top downvoter) are the line under the heading, each
  // with its emoji and its holders drawn as their chips. Read-only, like all
  // of the wall.
  import { tick } from 'svelte';
  import { fade } from 'svelte/transition';
  import { hash } from './constellation.js';
  import { capacityFrom, CYCLE_MS, fillShown, oneAt, swapSome } from './cycle.js';
  import { known } from './tags.js';
  import { t } from './i18n.svelte.js';
  import { crewColor, crewColors } from './constellation.js';
  import { FALLBACK_PALETTE } from './visuals/palette.js';
  import { awardParts, awardText, BADGES, badgesOf, centredCrew, crewMembership, playingRequester, playingSupporters, presentAwards } from './taste.js';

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
  const badges = $derived(badgesOf(people, playingSupporters(taste, playingTrackId)));
  // The same as the constellation: a crew's colour only for who is tied to it here.
  const crewOf = $derived(crewMembership(taste, online));
  // While a crew's song plays the list is that crew alone, the requester at
  // its head, under the crew's name; the wall shows only them too. Otherwise
  // everyone, whoever has a badge first. Then the list takes turns when not
  // all fit. The award holders need no place of their own: the award line
  // draws them as their chips.
  const centred = $derived(centredCrew(playingRequester(taste, playingTrackId), crewOf));
  const listed = $derived(centred.length ? people.filter((person) => centred.includes(person.id)) : people);
  // Its name, over the list it heads, in its colour: the wall leaves it off
  // the constellation, where it sat on top of the requester.
  const centredName = $derived.by(() => {
    if (!centred.length) return null;
    const id = crewOf.get(centred[0]);
    const name = (taste?.crews ?? []).find((crew) => crew.id === id)?.name;
    return name ? { id, name } : null;
  });
  const rankOf = (person) => {
    const place = centred.indexOf(person.id);
    if (place >= 0) return place - centred.length;
    return (badges.get(person.id) ?? []).length > 0 ? 0 : 1;
  };
  const ranked = $derived([...listed].sort((a, b) => rankOf(a) - rankOf(b)));
  const byId = $derived(new Map(people.map((person) => [person.id, person])));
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
    if (listed.length <= capacity) return;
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

  // The awards take turns. The timer hangs on how many there are, not on the
  // list: every vote republishes the taste map, and in a busy room that came
  // more often than AWARD_MS, restarting the timer before it ever fired.
  let awardIndex = $state(0);
  const awardCount = $derived(awards.length);
  $effect(() => {
    if (awardCount < 2) return;
    const timer = setInterval(() => (awardIndex = (awardIndex + 1) % awardCount), AWARD_MS);
    return () => clearInterval(timer);
  });
  const award = $derived(awards.length ? awards[awardIndex % awards.length] : null);

  // Someone's emoji one at a time, like the constellation: the label they
  // picked before their name, a badge the room gave them after it.
  let cycleStep = $state(0);

  /**
   * The emoji after someone's name, taking turns: the labels they picked,
   * then the badges the room gave them (admin, behind the playing song),
   * unless left out for the award line.
   */
  function emojisOf(person, withBadges = true) {
    const labels = known(person.tags).map((label) => ({ emoji: label.emoji, title: t(`tag.${label.code}`) }));
    if (!withBadges) return labels;
    const room = (badges.get(person.id) ?? []).map((badge) => ({ emoji: BADGES[badge], title: t(`screen.badge.${badge}`) }));
    return [...labels, ...room];
  }
  $effect(() => {
    const timer = setInterval(() => (cycleStep += 1), CYCLE_MS);
    return () => clearInterval(timer);
  });
</script>

{#snippet chip(person, emoji)}
  {#if crewOf.has(person.id)}
    <span class="crew" style:background={colors.get(crewOf.get(person.id)) ?? crewColor(crewOf.get(person.id))} aria-hidden="true"
    ></span>
  {/if}
  <span class="name">{person.name}</span>
  {#if emoji}
    <span class="badge" title={emoji.title} aria-label={emoji.title}>{emoji.emoji}</span>
  {/if}
{/snippet}

<section class="people" aria-label={t('screen.online', { count: here })}>
  {#if award}
    <div class="awards">
      {#key `${award.kind}:${award.userIds.join(',')}:${award.count}`}
        <!-- Above the names it explains. The award's own
             badge in front, so the line is the legend for the emoji next to
             the names here and in the constellation; whoever holds it is
             drawn as their chip (the badge leads the line already), so they need no
             place in the list. -->
        <p in:fade={{ duration: CROSSFADE_MS }} aria-label={awardText(award, names, songs, t)}>
          {#if BADGES[award.kind]}<span class="badge" aria-hidden="true">{BADGES[award.kind]}</span>{/if}
          {#each awardParts(award, songs, t) as part, index (index)}
            {#if 'person' in part && byId.has(part.person)}
              {@const person = byId.get(part.person)}
              <span class="holder" class:admin={ADMIN_ROLES.has(person.role)} aria-hidden="true"
                >{@render chip(person, oneAt(emojisOf(person, false), cycleStep, hash(person.id)))}</span
              >
            {:else}
              <span aria-hidden="true">{'person' in part ? (names.get(part.person) ?? '') : part.text}</span>
            {/if}
          {/each}
        </p>
      {/key}
    </div>
  {/if}
  <!-- One heading over the list: the centred crew's name while there is
       one, else how many are here. -->
  {#if centredName}
    {#key `${centredName.id}:${centredName.name}`}
      <div class="crew-name" style:color={colors.get(centredName.id) ?? crewColor(centredName.id)} in:fade={{ duration: CROSSFADE_MS }}>
        {centredName.name}
      </div>
    {/key}
  {:else}
    <strong class="online" in:fade={{ duration: CROSSFADE_MS }}>{t('screen.online', { count: here })}</strong>
  {/if}
  <div class="list" bind:this={list}>
    <ul>
      {#each shown as person (person.id)}
        <li class:admin={ADMIN_ROLES.has(person.role)} class:away={person.away} in:fade={{ duration: CROSSFADE_MS }}>
          {@render chip(person, oneAt(emojisOf(person), cycleStep, hash(person.id)))}
        </li>
      {/each}
      {#if listed.length > shown.length}
        <li class="more">{t('screen.onlineMore', { count: listed.length - shown.length })}</li>
      {/if}
    </ul>
    <!-- The measuring copy: everyone, in order, never seen. Each chip holds
         a label and a badge if its person has any, so the count does not
         change every time the emoji turn. -->
    <ul class="measure" aria-hidden="true" bind:this={measure}>
      {#each ranked as person (person.id)}
        <li>{@render chip(person, emojisOf(person)[0])}</li>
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

  /* In the crew name's place, the same size, so the list does not jump when
     one replaces the other. */
  .online {
    color: var(--accent);
    font-size: 1.15rem;
    line-height: 1.2;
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

  li,
  .holder {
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

  li.admin .name,
  .holder.admin .name {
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
    line-height: 1.7;
  }

  /* The centred crew's name, over its members at the head of the list. */
  .crew-name {
    font-weight: 800;
    font-style: italic;
    font-size: 1.15rem;
    letter-spacing: 0.02em;
    line-height: 1.2;
  }

  /* A chip in the sentence: the same as in the list, a touch tighter, and
     not dimmed like the words around it. */
  .holder {
    color: var(--fg);
    vertical-align: middle;
    margin: 0 0.1rem;
  }
</style>
