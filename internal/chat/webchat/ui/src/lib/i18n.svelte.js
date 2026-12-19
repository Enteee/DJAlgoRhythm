// The language the interface is rendered in, and the lookup that makes a
// language change re-render all of it.
//
// Bot messages are not in here: the server renders those per viewer and they
// arrive already translated. This module owns the app's own furniture — labels,
// placeholders, hints, aria text.
//
// Named .svelte.js because runes only compile in modules with that suffix, the
// same reason room.svelte.js is named that way.

import { nextIn, rotationFrom } from './rotation.js';
import en from './locales/en.js';
import de from './locales/de.js';
import deCH from './locales/de-ch.js';
import fr from './locales/fr.js';
import it from './locales/it.js';
import wae from './locales/wae.js';

const CATALOGS = { en, de, 'de-ch': deCH, wae, fr, it };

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
  { code: 'de-ch', label: 'Bärndütsch' },
  { code: 'wae', label: 'Wallissertiitsch' },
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
  // Wallissertiitsch formats numbers and dates the Swiss way.
  return lang === 'de-ch' || lang === 'wae' ? 'de-CH' : lang;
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
  /** The languages a rotation goes through: all of them unless told otherwise. */
  #rotation = LANGUAGES.map((language) => language.code);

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

  /**
   * Narrows the rotation to `codes` (the big screen's set, chosen by the
   * admins); an empty or unknown list means every language. While rotating,
   * a language just taken out of the set gives way to the first one at once
   * rather than holding for the rest of its minute.
   *
   * @param {string[] | null | undefined} codes
   */
  setRotation(codes) {
    this.#rotation = rotationFrom(
      codes,
      LANGUAGES.map((language) => language.code),
    );

    if (this.cycling && !this.#rotation.includes(this.lang)) {
      this.#switchTo(this.#rotation[0]);
    }
  }

  /** Moves to the next language in the rotation, wrapping at the end. */
  #advance() {
    this.#switchTo(nextIn(this.#rotation, this.lang));
  }

  /** An automatic switch, which the server has to hear about. */
  #switchTo(code) {
    if (code === this.lang) return;

    this.lang = code;
    this.#notify?.(code);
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
