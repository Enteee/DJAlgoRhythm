// What the big screen reads out of the room's taste map, shared by the
// people list and the constellation so the two never disagree. Pure, so it
// can be tested without Svelte.

/** Emoji for each badge, in the order they appear after a name. */
export const BADGES = {
  admin: '👑',
  playing: '🎶',
  trendsetter: '⭐',
  twins: '👯',
  bridge: '🌉',
  upvoter: '🙌',
  downvoter: '😴',
};

const BADGE_ORDER = Object.keys(BADGES);
const ADMIN_ROLES = new Set(['owner', 'admin']);

/**
 * Who stood behind the playing song: its latest entry's supporters, since a
 * song requested twice counts its most recent ones.
 *
 * @param {{songs: Array<{trackId: string, supporters: string[]}>} | null} taste
 * @param {string} trackId
 */
export function playingSupporters(taste, trackId) {
  if (!trackId) return new Set();

  const matches = (taste?.songs ?? []).filter((song) => song.trackId === trackId);

  return new Set(matches.at(-1)?.supporters ?? []);
}

/**
 * The awards whose winners are all here: one who left is not cheered for.
 *
 * @param {{awards: Array<{kind: string, userIds: string[]}>} | null} taste
 * @param {Set<string>} online
 */
export function presentAwards(taste, online) {
  return (taste?.awards ?? []).filter((award) => award.userIds.every((id) => online.has(id)));
}

/**
 * Each person's badges, in display order.
 *
 * @param {Array<{id: string, role: string}>} people
 * @param {Array<{kind: string, userIds: string[]}>} awards only those of people here
 * @param {Set<string>} playing who stood behind the song playing now
 * @returns {Map<string, string[]>} user ID to badge names (keys of BADGES)
 */
export function badgesOf(people, awards, playing) {
  const out = new Map(people.map((person) => [person.id, new Set()]));

  for (const person of people) {
    if (ADMIN_ROLES.has(person.role)) out.get(person.id).add('admin');
    if (playing.has(person.id)) out.get(person.id).add('playing');
  }

  for (const award of awards) {
    if (!(award.kind in BADGES)) continue;
    for (const id of award.userIds) out.get(id)?.add(award.kind);
  }

  return new Map([...out].map(([id, set]) => [id, BADGE_ORDER.filter((badge) => set.has(badge))]));
}

/**
 * One award as a line of text.
 *
 * @param {{kind: string, userIds: string[], trackId?: string, count: number}} award
 * @param {Map<string, string>} names user ID to display name
 * @param {Map<string, {title: string}>} songs track ID to song
 * @param {(key: string, vars?: object) => string} t
 */
export function awardText(award, names, songs, t) {
  const [first, second] = award.userIds.map((id) => names.get(id) ?? '');
  const count = award.count;

  switch (award.kind) {
    case 'twins':
      return t('screen.awardTwins', { a: first, b: second, count });
    case 'bridge':
      return t('screen.awardBridge', { name: first, count });
    case 'trendsetter':
      return t('screen.awardTrendsetter', { name: first, title: songs.get(award.trackId)?.title ?? '', count });
    case 'upvoter':
      return t('screen.awardUpvoter', { name: first, count });
    case 'downvoter':
      return t('screen.awardDownvoter', { name: first, count });
    default:
      return '';
  }
}

/**
 * How active each person has been: the songs they requested, upvoted or
 * downvoted in the taste map's window. The constellation sizes names by it.
 *
 * @param {{songs: Array<{supporters?: string[], downvoters?: string[]}>} | null} taste
 * @returns {Map<string, number>} user ID to count
 */
export function activityOf(taste) {
  const out = new Map();
  for (const song of taste?.songs ?? []) {
    for (const id of new Set([...(song.supporters ?? []), ...(song.downvoters ?? [])])) {
      out.set(id, (out.get(id) ?? 0) + 1);
    }
  }

  return out;
}
