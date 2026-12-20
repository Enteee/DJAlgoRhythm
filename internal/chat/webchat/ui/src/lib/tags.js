// The emoji labels people wear next to their names. A fixed set, the same as
// the server's (internal/chat/webchat/tags.go, a Go test keeps the two equal);
// the words are in the catalogs as tag.<code>. Everything here is public:
// labels show in the chat, the people list and on the big screen.

/** The groups, in the order the picker shows them. */
export const GROUPS = ['vibe', 'love', 'pronouns', 'tonight', 'speak'];

/**
 * The languages someone speaks: shown as flags alone, and the one group of
 * which someone may wear several. Every other group allows one.
 */
export const SPEAK = 'speak';


/** Every label. One per line: the Go test reads them from here. */
export const TAGS = [
  { code: 'hi', emoji: '👋', group: 'vibe' },
  { code: 'music', emoji: '🎧', group: 'vibe' },
  { code: 'quiet', emoji: '🔕', group: 'vibe' },
  { code: 'single', emoji: '💘', group: 'love' },
  { code: 'taken', emoji: '💍', group: 'love' },
  { code: 'she', emoji: '♀️', group: 'pronouns' },
  { code: 'he', emoji: '♂️', group: 'pronouns' },
  { code: 'they', emoji: '🟣', group: 'pronouns' },
  { code: 'any', emoji: '✨', group: 'pronouns' },
  { code: 'birthday', emoji: '🎂', group: 'tonight' },
  { code: 'host', emoji: '🏠', group: 'tonight' },
  { code: 'first', emoji: '🆕', group: 'tonight' },
  { code: 'far', emoji: '🧳', group: 'tonight' },
  { code: 'driver', emoji: '🚗', group: 'tonight' },
  { code: 'crew', emoji: '👯', group: 'tonight' },
  { code: 'bride', emoji: '👰', group: 'tonight' },
  { code: 'groom', emoji: '🤵', group: 'tonight' },
  { code: 'bestman', emoji: '🥂', group: 'tonight' },
  { code: 'bridesmaid', emoji: '💐', group: 'tonight' },
  { code: 'stag', emoji: '🦌', group: 'tonight' },
  { code: 'hen', emoji: '👑', group: 'tonight' },
  { code: 'photo', emoji: '📸', group: 'tonight' },
  { code: 'dj', emoji: '🎛️', group: 'tonight' },
  { code: 'bartender', emoji: '🍸', group: 'tonight' },
  { code: 'plusone', emoji: '➕', group: 'tonight' },
  { code: 'graduate', emoji: '🎓', group: 'tonight' },
  { code: 'en', emoji: '🇬🇧', group: 'speak' },
  { code: 'de', emoji: '🇩🇪', group: 'speak' },
  { code: 'fr', emoji: '🇫🇷', group: 'speak' },
  { code: 'it', emoji: '🇮🇹', group: 'speak' },
];

const BY_CODE = new Map(TAGS.map((tag) => [tag.code, tag]));

/** A label by its code, or undefined for one this build does not know. */
export function tagOf(code) {
  return BY_CODE.get(code);
}

/** The labels of a group, in catalog order. */
export function tagsIn(group) {
  return TAGS.filter((tag) => tag.group === group);
}

/** The group of someone's pronouns: shown before their name, never taking turns with the rest. */
export const PRONOUNS = 'pronouns';

/** Someone's pronoun label, or undefined. */
export function pronounOf(codes) {
  return known(codes).find((tag) => tag.group === PRONOUNS);
}

/** Known labels only, in catalog order. */
export function known(codes) {
  const set = new Set(codes ?? []);
  return TAGS.filter((tag) => set.has(tag.code));
}

/**
 * The selection after tapping a label: off when it was on; on otherwise,
 * replacing the one already picked in its group, except for languages,
 * which add up.
 *
 * @param {string[]} selected
 * @param {string} code
 * @returns {string[]}
 */
export function toggle(selected, code) {
  const tag = tagOf(code);
  if (!tag) return selected;
  if (selected.includes(code)) return selected.filter((c) => c !== code);
  if (tag.group === SPEAK) return [...selected, code];
  return [...selected.filter((c) => tagOf(c)?.group !== tag.group), code];
}
