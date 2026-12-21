<script>
  // Who is in the room, grouped by crew (the same crews, names and colours as
  // the big screen: crewMembership, crewColors over the playing cover), then
  // everyone in none. Administrators can make someone an admin here, or take
  // it back from someone they (or another admin) promoted. The server decides:
  // these buttons only appear for admins, and the server refuses anyone else.
  import { room } from './room.svelte.js';
  import { t } from './i18n.svelte.js';
  import { crewColor, crewColors } from './constellation.js';
  import { crewMembership } from './taste.js';
  import { FALLBACK_PALETTE, loadCover } from './visuals/palette.js';
  import Avatar from './Avatar.svelte';
  import TagChips from './TagChips.svelte';
  import ProfileView from './ProfileView.svelte';

  let { onclose } = $props();

  const ADMIN_ROLES = new Set(['owner', 'admin']);
  /** How long an armed button waits for its second tap. */
  const CONFIRM_MS = 4000;

  const people = $derived(
    [...room.presence].sort((a, b) => {
      const byRole = Number(isAdmin(b)) - Number(isAdmin(a));
      return byRole || a.name.localeCompare(b.name);
    }),
  );

  // The crews' colours come from the playing song's cover, as on the wall.
  let palette = $state(FALLBACK_PALETTE);
  $effect(() => {
    let stale = false;
    loadCover(room.nowPlaying?.artPath ?? '').then((cover) => {
      if (!stale) palette = cover.palette;
    });
    return () => {
      stale = true;
    };
  });

  const crewOf = $derived(crewMembership(room.taste, new Set(people.map((user) => user.id))));
  const colors = $derived(crewColors((room.taste?.crews ?? []).map((crew) => crew.id), palette));

  // A group per crew with someone here, biggest first, under its name (a
  // number until the AI has named it); then everyone in no crew. No crews at
  // all: one list without a heading, as before.
  const groups = $derived.by(() => {
    const crews = (room.taste?.crews ?? [])
      .map((crew, index) => ({
        id: crew.id,
        name: crew.name || t('people.crewUnnamed', { number: index + 1 }),
        color: colors.get(crew.id) ?? crewColor(crew.id),
        members: people.filter((user) => crewOf.get(user.id) === crew.id),
      }))
      .filter((crew) => crew.members.length)
      .sort((a, b) => b.members.length - a.members.length);
    const rest = people.filter((user) => !crewOf.has(user.id));
    if (!crews.length) return [{ id: '', name: '', color: '', members: rest }];
    return rest.length ? [...crews, { id: '', name: t('people.noCrew'), color: '', members: rest }] : crews;
  });
  /** Everyone in the order shown, for stepping through profiles. */
  const ordered = $derived(groups.flatMap((group) => group.members));

  /** The user ID whose button was tapped once and now asks to confirm. */
  let armed = $state('');
  let armedTimer;

  function isAdmin(user) {
    return ADMIN_ROLES.has(user.role);
  }

  /** What an admin viewer may do to this person, if anything. */
  function actionFor(user) {
    if (!room.isAdmin || user.id === room.self?.id) return null;
    if (!isAdmin(user)) return 'promote';
    // Admins who have the admin link could simply open it again.
    return user.viaLink ? null : 'demote';
  }

  function tap(user, action) {
    if (armed !== user.id) {
      armed = user.id;
      clearTimeout(armedTimer);
      armedTimer = setTimeout(() => (armed = ''), CONFIRM_MS);
      return;
    }

    armed = '';
    clearTimeout(armedTimer);
    room.setRole(user.id, action === 'promote');
  }
</script>

<!-- Layout (sidebar on wide screens, drawer on narrow) is owned by App.svelte;
     this component is only the contents. -->
<div class="grip" aria-hidden="true"></div>

<header>
  <h2>{t('people.title', { count: people.length })}</h2>
  <button type="button" class="close" aria-label={t('people.close')} onclick={onclose}>✕</button>
</header>

{#if room.viewing}
  <ProfileView people={ordered} onback={() => (room.viewing = '')} onwrite={() => onclose?.()} />
{:else}
<ul class="body">
  {#each groups as group (group.id)}
    {#if group.name}
      <li class="crew-head">
        {#if group.color}<span class="crew-dot" style:background={group.color} aria-hidden="true"></span>{/if}
        {group.name}
      </li>
    {/if}
    {#each group.members as user (user.id)}
      {@render row(user)}
    {/each}
  {/each}
</ul>
{#if room.isAdmin}
  <p class="hint">{t('people.hint')}</p>
{/if}
{/if}

{#snippet row(user)}
    {@const action = actionFor(user)}
    <li class:away={user.away}>
      <!-- Tapping someone opens their profile. -->
      <button type="button" class="who" onclick={() => (room.viewing = user.id)}>
        <Avatar userId={user.id} name={user.name} drawing={room.drawings[user.id]} size="2rem" />
        <span class="name">
          {user.name}
          {#if user.id === room.self?.id}<span class="you">{t('people.you')}</span>{/if}
          <TagChips codes={room.tagsOf(user.id)} />
        </span>
      </button>

      {#if room.canMessage(user.id)}
        <button
          type="button"
          class="whisper"
          aria-label={t('private.messageTo', { name: user.name })}
          title={t('private.messageTo', { name: user.name })}
          onclick={() => {
            room.startPrivate(user);
            onclose?.();
          }}>✉️</button
        >
      {/if}

      {#if isAdmin(user)}
        <span class="badge" title={user.viaLink ? t('people.viaLink') : undefined}>
          {t('bar.adminBadge')}
        </span>
      {/if}

      {#if action}
        <button
          type="button"
          class:armed={armed === user.id}
          class:demote={action === 'demote'}
          onclick={() => tap(user, action)}
        >
          {#if armed === user.id}
            {t('people.confirm')}
          {:else if action === 'promote'}
            {t('people.makeAdmin')}
          {:else}
            {t('people.removeAdmin')}
          {/if}
        </button>
      {/if}
    </li>
{/snippet}

<style>
  /* Drawer handle; only visible in the narrow-screen layout. */
  .grip {
    display: none;
    width: 2.5rem;
    height: 0.25rem;
    border-radius: 999px;
    background: var(--line);
    margin: 0.5rem auto 0;
    flex: none;
  }

  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0.75rem 1rem 0.5rem;
    flex: none;
  }

  h2 {
    margin: 0;
    font-size: 1rem;
  }

  .close {
    background: transparent;
    border: 0;
    color: var(--dim);
    font-size: 1rem;
    padding: 0.25rem 0.4rem;
  }

  .body {
    list-style: none;
    margin: 0;
    padding: 0 1rem 0.5rem;
    overflow-y: auto;
    flex: 1;
    min-height: 0;
  }

  li {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.45rem 0;
    border-bottom: 1px solid var(--line);
  }

  /* A crew's name over its members, with its colour as on the big screen. */
  li.crew-head {
    gap: 0.4rem;
    padding: 0.8rem 0 0.25rem;
    font-weight: 700;
    font-size: 0.85rem;
    color: var(--dim);
    border-bottom: none;
  }

  .crew-dot {
    width: 0.65rem;
    height: 0.65rem;
    border-radius: 50%;
    flex: none;
  }

  /* Left a moment ago; listed until the server's presence grace is over. */
  li.away {
    opacity: 0.5;
  }

  li button.who {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 0.55rem;
    background: transparent;
    border: 0;
    padding: 0;
    font-size: inherit;
    text-align: left;
    color: inherit;
  }

  .name {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }

  .you {
    color: var(--dim);
    font-size: 0.85em;
    margin-left: 0.25rem;
  }

  .badge {
    font-size: 0.72em;
    color: var(--accent);
    border: 1px solid var(--accent);
    border-radius: 999px;
    padding: 0 0.4rem;
    flex: none;
  }

  li button {
    flex: none;
    background: var(--panel-raised);
    border: 1px solid var(--line);
    border-radius: 0.5rem;
    padding: 0.25rem 0.6rem;
    font-size: 0.82em;
  }

  li button.whisper {
    border-style: dashed;
    border-color: var(--private);
  }

  li button.demote {
    color: var(--dim);
  }

  li button.armed {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-ink);
    font-weight: 600;
  }

  .hint {
    font-size: 0.78em;
    color: var(--dim);
    margin: 0;
    padding: 0.5rem 1rem 1rem;
    flex: none;
  }

  @media (max-width: 48rem) {
    .grip {
      display: block;
    }
  }
</style>
