// What the big screen reads out of the room's taste map, shared by the
// people list and the constellation so the two never disagree. Pure, so it
// can be tested without Svelte.

import { backbone, BACKBONE_PER_PERSON, BACKBONE_REQUESTER, edgeKey } from './constellation.js';

/** Emoji for each badge, in the order they appear after a name. */
export const BADGES = {
  playing: '🎶',
  trendsetter: '⭐',
  twins: '👯',
  dancing: '💃',
  bridge: '🌉',
  upvoter: '🙌',
  downvoter: '😴',
};

const BADGE_ORDER = Object.keys(BADGES);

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
 * Who asked for the playing song: its latest entry's requester, or '' for a
 * song the bot picked or that is not in the taste map. The constellation
 * holds them in the middle of the wall while their song plays.
 *
 * @param {{songs: Array<{trackId: string, requester?: string}>} | null} taste
 * @param {string} trackId
 */
export function playingRequester(taste, trackId) {
  if (!trackId) return '';

  const matches = (taste?.songs ?? []).filter((song) => song.trackId === trackId);

  return matches.at(-1)?.requester ?? '';
}

/**
 * The crew the wall centres on: the playing song's requester first, then the
 * others of their crew who wear it here (crewOf, from crewMembership). Empty
 * when nobody asked for the song or they are in no crew, so the people list
 * goes on as it was.
 *
 * @param {string} requester user ID, or ''
 * @param {Map<string, string>} crewOf user ID to crew ID
 * @returns {string[]}
 */
export function centredCrew(requester, crewOf) {
  const crew = requester && crewOf.get(requester);
  if (!crew) return [];

  return [requester, ...[...crewOf].filter(([id, of]) => of === crew && id !== requester).map(([id]) => id)];
}

/**
 * The song most their own of those two people share: the one the fewest
 * people stood behind, so a niche song both loved beats a hit the whole room
 * did. Ties go by a pick fixed by the pair, so it holds still. Null for none.
 *
 * @param {string[]} trackIds the songs the pair shares
 * @param {Map<string, {supporters?: string[]}>} songs track ID to song
 * @param {string} pair a key for the pair, for the ties
 * @param {(text: string) => number} hash
 * @returns {string | null}
 */
export function pairSong(trackIds, songs, pair, hash) {
  let best = null;
  let fewest = Infinity;
  let tie = -1;
  for (const id of trackIds ?? []) {
    const count = songs.get(id)?.supporters?.length ?? Infinity;
    const draw = hash(pair + id);
    if (count < fewest || (count === fewest && draw > tie)) {
      best = id;
      fewest = count;
      tie = draw;
    }
  }
  return best;
}

/**
 * The likes between two taste maps: everyone newly among a song's
 * supporters, as a like from them to whoever requested it. A song is matched
 * by its track and requester, so the same track asked for again is its own.
 * Requesters' own support and songs nobody requested are not likes. The
 * first map has no "before" and gives none.
 *
 * @param {{songs: Array<{trackId: string, requester?: string, supporters?: string[]}>} | null} previous
 * @param {{songs: Array<{trackId: string, requester?: string, supporters?: string[]}>} | null} current
 * @returns {Array<{from: string, to: string, trackId: string}>}
 */
export function newLikes(previous, current) {
  if (!previous) return [];
  const before = new Map((previous.songs ?? []).map((song) => [`${song.trackId}|${song.requester ?? ''}`, new Set(song.supporters ?? [])]));
  const likes = [];
  for (const song of current?.songs ?? []) {
    if (!song.requester) continue;
    const had = before.get(`${song.trackId}|${song.requester}`) ?? new Set();
    for (const id of song.supporters ?? []) {
      if (id !== song.requester && !had.has(id)) likes.push({ from: id, to: song.requester, trackId: song.trackId });
    }
  }
  return likes;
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
 * Each person's badges, in display order: standing behind the playing
 * song. Awards are not among them: the award line draws whoever holds one as
 * their chip, under the award's own emoji. Admins wear none: they are told
 * apart by their name (bold on the wall, in the accent on the chips).
 *
 * @param {Array<{id: string, role: string}>} people
 * @param {Set<string>} playing who stood behind the song playing now
 * @returns {Map<string, string[]>} user ID to badge names (keys of BADGES)
 */
export function badgesOf(people, playing) {
  const out = new Map(people.map((person) => [person.id, new Set()]));

  for (const person of people) {
    if (playing.has(person.id)) out.get(person.id).add('playing');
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
  return awardParts(award, songs, t)
    .map((part) => ('person' in part ? (names.get(part.person) ?? '') : part.text))
    .join('');
}

/** Stands in for a person while the catalog fills in the sentence; never typed. */
const PERSON_MARK = '\u2063';

/**
 * One award as a sentence in parts, so the screen can draw each person in it
 * as their chip: text parts as {text}, people as {person: userId}, in the
 * order the language puts them.
 *
 * @param {{kind: string, userIds: string[], trackId?: string, count: number}} award
 * @param {Map<string, {title: string}>} songs track ID to song
 * @param {(key: string, vars?: object) => string} t
 * @returns {Array<{text: string} | {person: string}>}
 */
export function awardParts(award, songs, t) {
  const marks = award.userIds.map((_, index) => `${PERSON_MARK}${index}${PERSON_MARK}`);
  const sentence = awardSentence(award, marks, songs, t);
  const parts = [];
  sentence.split(PERSON_MARK).forEach((piece, index) => {
    // Odd pieces are the person indexes between two marks.
    if (index % 2) parts.push({ person: award.userIds[Number(piece)] });
    else if (piece) parts.push({ text: piece });
  });
  return parts;
}

/** The catalog's sentence for an award, with the given stand-ins for its people. */
function awardSentence(award, [first, second], songs, t) {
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
    case 'dancing':
      return t('screen.awardDancing', { a: first, b: second });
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

/** The fewest members a crew needs on the wall, as on the server (minCrewSize). */
export const MIN_CREW = 3;

/**
 * Who wears which crew on the wall: a member only if their links tie them to
 * at least MIN_CREW present members of that crew, themselves included.
 *
 * The server forms crews over everyone who voted tonight, so a crew can hang
 * together through someone who has left; the wall only draws links between
 * people who are here, and those members sat under the crew's name with no
 * line to anyone in it. Here each crew's present members are split by the
 * links among themselves, and only groups big enough to be a crew keep its
 * colour and name. A crew that splits into two such groups keeps both.
 *
 * @param {{crews?: Array<{id: string, members: string[]}>, edges?: Array<{a: string, b: string}>} | null} taste
 * @param {Set<string>} present user IDs on the wall
 * @returns {Map<string, string>} user ID to crew ID
 */
export function crewMembership(taste, present) {
  const out = new Map();

  for (const crew of taste?.crews ?? []) {
    const members = new Set(crew.members.filter((id) => present.has(id)));
    const next = new Map([...members].map((id) => [id, []]));
    for (const edge of taste?.edges ?? []) {
      if (members.has(edge.a) && members.has(edge.b)) {
        next.get(edge.a).push(edge.b);
        next.get(edge.b).push(edge.a);
      }
    }

    const seen = new Set();
    for (const start of members) {
      if (seen.has(start)) continue;

      const group = [];
      const todo = [start];
      seen.add(start);
      while (todo.length) {
        const id = todo.pop();
        group.push(id);
        for (const other of next.get(id)) {
          if (!seen.has(other)) {
            seen.add(other);
            todo.push(other);
          }
        }
      }

      if (group.length >= MIN_CREW) for (const id of group) out.set(id, crew.id);
    }
  }

  return out;
}

/**
 * Who asked for a track, as a user ID, from the taste map; '' for a song the
 * AI DJ queued or one the map does not know.
 *
 * @param {{songs?: Array<{trackId: string, requester?: string}>} | null} taste
 * @param {string} trackId
 */
export function requesterOf(taste, trackId) {
  if (!trackId) return '';
  return taste?.songs?.find((song) => song.trackId === trackId)?.requester ?? '';
}

/** How many of the wall's pairs the award line names, strongest first. */
export const DANCING_PAIRS = 3;

/**
 * Who dances together: pairs the constellation joins with a line, as entries
 * for the award line ({kind: 'dancing'}). The same backbone the wall draws
 * (constellation.js), over the same people: the centred crew while one has
 * the middle, else everyone here. The wall also draws a new link while it
 * flashes and a like's for its visit; those come and go too fast for a line
 * that takes turns, so they are left out. The strongest few only: in a big
 * room every pair would push the awards off the line.
 *
 * @param {{edges?: Array<{a: string, b: string, weight: number}>} | null} taste
 * @param {Set<string>} onWall who the wall shows
 * @param {string} requester whoever asked for the playing song, or ''
 * @param {boolean} crewCentred whether a crew has the middle
 * @returns {Array<{kind: 'dancing', userIds: string[], count: number}>}
 */
export function dancingPairs(taste, onWall, requester, crewCentred, limit = DANCING_PAIRS) {
  const edges = (taste?.edges ?? []).filter((edge) => onWall.has(edge.a) && onWall.has(edge.b));
  const drawn = backbone(edges, (id) => (id === requester || crewCentred ? BACKBONE_REQUESTER : BACKBONE_PER_PERSON));

  return [...drawn]
    .sort((x, y) => y.weight - x.weight || edgeKey(x.a, x.b).localeCompare(edgeKey(y.a, y.b)))
    .slice(0, limit)
    .map((edge) => ({ kind: 'dancing', userIds: [edge.a, edge.b], count: Math.round(edge.weight) }));
}

/**
 * Who someone dances with: the people the constellation joins them to with a
 * line, strongest first. The wall's own backbone over everyone here, with the
 * same budget for all; the wall's narrower moments (the playing song's
 * requester keeping one line, a crew alone in the middle) would make
 * someone's partners on their phone come and go with every song.
 *
 * @param {{edges?: Array<{a: string, b: string, weight: number}>} | null} taste
 * @param {string} me
 * @param {Set<string>} here who is in the room
 * @returns {string[]} user IDs
 */
export function partnersOf(taste, me, here) {
  if (!me || !here.has(me)) return [];

  const edges = (taste?.edges ?? []).filter((edge) => here.has(edge.a) && here.has(edge.b));

  return backbone(edges, BACKBONE_PER_PERSON)
    .filter((edge) => edge.a === me || edge.b === me)
    .sort((x, y) => y.weight - x.weight || edgeKey(x.a, x.b).localeCompare(edgeKey(y.a, y.b)))
    .map((edge) => (edge.a === me ? edge.b : edge.a));
}
