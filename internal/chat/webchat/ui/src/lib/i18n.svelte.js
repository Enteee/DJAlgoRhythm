// The language the interface is rendered in, and the lookup that makes a
// language change re-render all of it.
//
// Bot messages are not in here: the server renders those per viewer and they
// arrive already translated. This module owns the app's own furniture — labels,
// placeholders, hints, aria text.
//
// Named .svelte.js because runes only compile in modules with that suffix, the
// same reason room.svelte.js is named that way.

import en from './locales/en.js';
import de from './locales/de.js';
import deCH from './locales/de-ch.js';
import fr from './locales/fr.js';
import it from './locales/it.js';

const CATALOGS = { en, de, 'de-ch': deCH, fr, it };

export const DEFAULT_LANG = 'en';

/**
 * Supported languages in menu order, matching the Go registry.
 *
 * The labels are endonyms and are deliberately identical in every catalog:
 * someone who landed in the wrong language has to be able to recognise their
 * own in the list without being able to read the rest of the interface.
 */
export const LANGUAGES = [
  { code: 'en', label: 'English' },
  { code: 'de', label: 'Deutsch' },
  { code: 'de-ch', label: 'Schwiizerdütsch' },
  { code: 'fr', label: 'Français' },
  { code: 'it', label: 'Italiano' },
];

/**
 * The code for "do not settle on one language": cycle through them all.
 *
 * Not a catalog, so every lookup has to go past it. It is stored like a real
 * choice, because it is one.
 */
export const CYCLE = 'cycle';

/** How long each language holds before the next one. */
const CYCLE_INTERVAL_MS = 60_000;

/** Namespaced, because the app is served from /chat/ on a shared origin. */
const STORAGE_KEY = 'djalgorhythm.lang';

/**
 * Browser tags that mean one of ours without looking like it. A Swiss phone can
 * genuinely report gsw; we carry it as de-ch because that is what Intl has
 * plural and date data for.
 */
const ALIASES = { gsw: 'de-ch' };

const PLACEHOLDER = /\{(\w+)\}/g;

/** Our wire code as a tag Intl and the DOM understand. */
function intlTag(lang) {
  return lang === 'de-ch' ? 'de-CH' : lang;
}

class I18n {
  /** The language every string renders in. */
  lang = $state(DEFAULT_LANG);

  /**
   * Where `lang` came from: 'user' (the switcher), 'stored' (an earlier
   * switcher choice), 'browser' (negotiated from navigator), 'screen' (the big
   * screen's rotation, never stored) or 'default'.
   * Only 'default' lets the server's answer win, because a stored choice or a
   * browser hint is better information about this person than the DJ's config.
   */
  source = $state('default');

  /** Whether the language is rotating rather than settled. */
  cycling = $state(false);

  #timer = null;
  #notify = null;

  // Rebuilt only when the language actually changes: constructing an Intl
  // formatter is not free, and t() runs on every render of every string.
  #plural = $derived(new Intl.PluralRules(intlTag(this.lang)));
  #number = $derived(new Intl.NumberFormat(intlTag(this.lang)));
  #list = $derived(
    typeof Intl.ListFormat === 'function'
      ? new Intl.ListFormat(intlTag(this.lang), { type: 'conjunction' })
      : null,
  );

  /** The DOM's and Intl's idea of the current language. */
  get tag() {
    return intlTag(this.lang);
  }

  /**
   * Translates `key`, filling {named} placeholders from `vars`.
   *
   * Reading this.lang — through the catalog lookup and the derived formatters —
   * is what makes every call site re-render when the language changes, so this
   * has to be called during render: from markup, or from inside $derived.
   * A bare `const label = t('x')` in a component's script runs once and
   * freezes at the startup language. It compiles, and it is wrong.
   */
  t(key, vars) {
    // Falls back per key rather than per catalog, the way the Go side does: a
    // half-finished locale shows one English sentence rather than a raw key.
    const entry = CATALOGS[this.lang]?.[key] ?? CATALOGS[DEFAULT_LANG][key];
    if (entry === undefined) return key;

    let template = entry;

    if (typeof entry === 'object') {
      const count = vars?.count;
      template =
        (count === undefined ? entry.other : entry[this.#plural.select(count)]) ?? entry.other;
    }

    if (!vars) return template;

    return template.replace(PLACEHOLDER, (whole, name) => {
      const value = vars[name];
      // An unknown placeholder is left verbatim so a typo is visible rather
      // than silently becoming "undefined".
      if (value === undefined) return whole;

      return typeof value === 'number' ? this.#number.format(value) : String(value);
    });
  }

  /** Joins names with the language's own conjunction: "A und B", "A et B". */
  list(names) {
    return this.#list ? this.#list.format(names) : names.join(', ');
  }

  /**
   * Switches language. `source` is not 'user' for the automatic picks, so a
   * browser guess never looks like a deliberate choice afterwards.
   *
   * Passing CYCLE starts rotating through every language instead of settling
   * on one.
   */
  use(code, { source = 'user' } = {}) {
    if (code === CYCLE) {
      this.#startCycling(source);

      return;
    }

    this.#stopCycling();
    this.lang = CATALOGS[code] ? code : DEFAULT_LANG;
    this.source = source;
    this.#remember(source === 'user' ? this.lang : null);
  }

  /**
   * Registers what to call when the language changes on its own.
   *
   * The server renders bot messages per viewer, so it has to be told about
   * every switch — including the ones nobody clicked. A callback rather than
   * an import, because the room already imports this module and the other
   * direction would close the loop.
   */
  onAutoChange(notify) {
    this.#notify = notify;
  }

  /**
   * Starts rotating through the languages, one a minute.
   *
   * The timer lives here rather than in an effect inside the picker: the
   * picker is a dropdown that unmounts the moment it closes, which is about a
   * second after anyone chooses this.
   */
  #startCycling(source) {
    this.#remember(source === 'user' ? CYCLE : null);
    this.source = source;

    if (this.cycling) return;

    this.cycling = true;
    // Holds the language it is already showing for a full interval first,
    // rather than jumping the instant it is chosen.
    this.#timer = setInterval(() => this.#advance(), CYCLE_INTERVAL_MS);
  }

  #stopCycling() {
    if (!this.cycling) return;

    clearInterval(this.#timer);
    this.#timer = null;
    this.cycling = false;
  }

  /** Moves to the next language in menu order, wrapping at the end. */
  #advance() {
    const at = LANGUAGES.findIndex((language) => language.code === this.lang);
    const next = LANGUAGES[(at + 1) % LANGUAGES.length];

    this.lang = next.code;
    this.#notify?.(next.code);
  }

  /** Persists a choice, or does nothing when there is nothing to persist. */
  #remember(choice) {
    if (choice === null) return;

    try {
      localStorage.setItem(STORAGE_KEY, choice);
    } catch {
      // Private-mode Safari throws on write. Losing the preference on reload
      // beats refusing to switch language at all.
    }
  }
}

export const i18n = new I18n();

/** Shorthand so call sites read `{t('bar.queue')}`. */
export const t = (key, vars) => i18n.t(key, vars);

/**
 * Picks the best supported language from a browser preference list. An exact
 * match wins over a base language, so de-CH stays Swiss while de-AT becomes
 * plain German — the same resolution the Go side does for Accept-Language.
 */
export function negotiate(tags) {
  for (const raw of tags ?? []) {
    const tag = String(raw).toLowerCase();
    if (CATALOGS[tag]) return tag;
    if (ALIASES[tag]) return ALIASES[tag];

    const base = tag.split('-')[0];
    if (ALIASES[base]) return ALIASES[base];
    if (CATALOGS[base]) return base;
  }

  return '';
}

/** Resolves the startup language. Called before the app mounts. */
export function init() {
  let stored = '';

  try {
    stored = localStorage.getItem(STORAGE_KEY) ?? '';
  } catch {
    // Unreadable storage just means we negotiate afresh.
  }

  const guess = negotiate(navigator.languages ?? [navigator.language]);

  if (stored === CYCLE) {
    // Start the rotation from the language this browser would have picked,
    // so the first minute after a reload is still the readable one.
    if (guess) i18n.use(guess, { source: 'stored' });
    i18n.use(CYCLE, { source: 'stored' });
  } else if (CATALOGS[stored]) {
    i18n.use(stored, { source: 'stored' });
  } else if (guess) {
    i18n.use(guess, { source: 'browser' });
  }

  document.documentElement.lang = i18n.tag;
}

/**
 * Markdown-style links as the bot writes them: [visible text](https://…).
 *
 * The label is matched lazily but may itself contain brackets, because track
 * titles routinely do — "Song [Radio Edit]" would otherwise fail to match and
 * show the raw markup.
 *
 * The catalogs carry this rather than bare URLs so that a message reads
 * "Added: Jorja Smith - Be Honest" with the name itself clickable, instead of
 * trailing forty characters of open.spotify.com nobody wants to look at.
 */
const LINK = /\[([^\n]*?)\]\((https?:\/\/[^\s)]+)\)/g;

/**
 * Splits text into plain and linked runs, in order.
 *
 * Only http and https are matched, and the href never comes from anywhere but
 * this pattern, so there is no javascript: to smuggle in. Applied to the bot's
 * own messages only — what a person typed stays verbatim, brackets and all.
 *
 * @param {string} text
 * @returns {Array<{text: string, href?: string}>}
 */
export function linkify(text) {
  const parts = [];
  let at = 0;

  for (const match of String(text ?? '').matchAll(LINK)) {
    if (match.index > at) {
      parts.push({ text: text.slice(at, match.index) });
    }

    parts.push({ text: match[1], href: match[2] });
    at = match.index + match[0].length;
  }

  if (at < text.length) {
    parts.push({ text: text.slice(at) });
  }

  return parts;
}

/** The same text with its links flattened to their labels. */
export function unlink(text) {
  return String(text ?? '').replace(LINK, '$1');
}
