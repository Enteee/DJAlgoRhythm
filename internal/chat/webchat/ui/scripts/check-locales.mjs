#!/usr/bin/env node
// Checks the interface's translation catalogs against English.
//
// There is no JS test framework here on purpose; this is a dependency-free
// script run by `make check`. It catches the four things that otherwise ship
// silently: a key one locale forgot, a key only one locale has, a {placeholder}
// renamed during translation, and a plural that is a plain string in one
// language and an object in another.
//
// It also flags the one Svelte 5 trap this design has: `const label = t('x')`
// in a component script runs once and freezes at the startup language. It
// compiles, there is no warning, and nobody notices until they switch language.

import { readdir, readFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const localesDir = resolve(here, '../src/lib/locales');
const sourceDir = resolve(here, '../src');

const REFERENCE = 'en';

// Dialects fall back to their base language, so they are allowed to be sparse:
// a key belongs in one only where the dialect differs. Everything else must be
// complete, because its own fallback is English.
const DIALECTS = new Set(['de-ch', 'wae']);

// Keys built at runtime rather than written literally.
// error.* are the server's refusal codes, notice.* what room.flash() is handed
// for things that happen to a person without them asking, screen.badge.* the
// big screen's badges, named by the award they stand for, tag.* and
// tagGroup.* the profile labels and their groups, named by tags.js, mood.*
// the room's moods, named by mood.js.
const DYNAMIC_PREFIXES = ['error.', 'notice.', 'screen.badge.', 'tag.', 'tagGroup.', 'mood.'];

const problems = [];

function report(message) {
  problems.push(message);
}

/** Returns the {named} placeholders in a template, as a sorted list. */
function placeholders(template) {
  return [...String(template).matchAll(/\{(\w+)\}/g)].map((match) => match[1]).sort();
}

/** Returns every string a catalog entry can render, so plurals are covered. */
function templatesOf(entry) {
  return typeof entry === 'object' ? Object.values(entry) : [entry];
}

async function loadCatalogs() {
  const files = (await readdir(localesDir)).filter((name) => name.endsWith('.js'));
  const catalogs = {};

  for (const file of files) {
    const code = file.replace(/\.js$/, '');
    catalogs[code] = (await import(join(localesDir, file))).default;
  }

  return catalogs;
}

function checkKeySets(catalogs) {
  const referenceKeys = new Set(Object.keys(catalogs[REFERENCE]));

  for (const [code, catalog] of Object.entries(catalogs)) {
    if (code === REFERENCE) continue;

    const keys = new Set(Object.keys(catalog));

    // An extra key is always wrong: a typo, or one deleted everywhere but here.
    for (const key of keys) {
      if (!referenceKeys.has(key)) {
        report(`${code}: has "${key}", which ${REFERENCE} does not`);
      }
    }

    if (DIALECTS.has(code)) continue;

    for (const key of referenceKeys) {
      if (!keys.has(key)) {
        report(`${code}: missing "${key}"`);
      }
    }
  }
}

function checkShapesAndPlaceholders(catalogs) {
  const reference = catalogs[REFERENCE];

  for (const [code, catalog] of Object.entries(catalogs)) {
    if (code === REFERENCE) continue;

    for (const [key, entry] of Object.entries(catalog)) {
      const referenceEntry = reference[key];
      if (referenceEntry === undefined) continue;

      const wantPlural = typeof referenceEntry === 'object';
      if (wantPlural !== (typeof entry === 'object')) {
        report(
          `${code}: "${key}" is ${wantPlural ? 'a plain string' : 'a plural object'}, ` +
            `but ${REFERENCE} has ${wantPlural ? 'a plural object' : 'a plain string'}`,
        );

        continue;
      }

      if (wantPlural && entry.other === undefined) {
        report(`${code}: plural "${key}" has no "other" form`);
      }

      // Compare against every form the reference can render, since a plural's
      // singular and plural may legitimately name the same placeholders.
      const want = new Set(templatesOf(referenceEntry).flatMap(placeholders));

      for (const template of templatesOf(entry)) {
        for (const name of placeholders(template)) {
          if (!want.has(name)) {
            report(`${code}: "${key}" uses {${name}}, which ${REFERENCE} does not`);
          }
        }
      }
    }
  }
}

async function sourceFiles(dir) {
  const out = [];

  for (const entry of await readdir(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name);

    if (entry.isDirectory()) {
      if (entry.name === 'locales') continue;

      out.push(...(await sourceFiles(path)));

      continue;
    }

    // The i18n module defines t(); it does not call it with literal keys, and
    // its doc comments mention some by way of example.
    if (entry.name === 'i18n.svelte.js') continue;

    // Plain modules too (lib/taste.js renders the awards), but not tests,
    // which call t() with whatever suits them.
    if (entry.name.endsWith('.svelte') || (entry.name.endsWith('.js') && !entry.name.endsWith('.test.js'))) {
      out.push(path);
    }
  }

  return out;
}

async function checkCallSites(catalogs) {
  const referenceKeys = new Set(Object.keys(catalogs[REFERENCE]));
  const used = new Set();

  for (const path of await sourceFiles(sourceDir)) {
    const source = await readFile(path, 'utf8');

    for (const match of source.matchAll(/\bt\(\s*'([\w.]+)'/g)) {
      used.add(match[1]);

      if (!referenceKeys.has(match[1])) {
        report(`${path}: uses "${match[1]}", which no catalog defines`);
      }
    }

    // The Svelte 5 trap: a bare const freezes at the startup language.
    for (const match of source.matchAll(/^\s*(?:const|let)\s+\w+\s*=\s*t\(/gm)) {
      report(
        `${path}: "${match[0].trim()}…" assigns t() to a plain binding, which freezes at the ` +
          `startup language — wrap it in $derived`,
      );
    }
  }

  for (const key of referenceKeys) {
    if (used.has(key) || DYNAMIC_PREFIXES.some((prefix) => key.startsWith(prefix))) continue;

    report(`${REFERENCE}: "${key}" is defined but never used`);
  }
}

const catalogs = await loadCatalogs();

if (!catalogs[REFERENCE]) {
  console.error(`No ${REFERENCE}.js in ${localesDir}`);
  process.exit(1);
}

checkKeySets(catalogs);
checkShapesAndPlaceholders(catalogs);
await checkCallSites(catalogs);

if (problems.length > 0) {
  console.error(`❌ ${problems.length} problem(s) in the translation catalogs:\n`);
  for (const problem of problems) console.error(`  ${problem}`);
  process.exit(1);
}

const counts = Object.entries(catalogs)
  .map(([code, catalog]) => `${code} ${Object.keys(catalog).length}`)
  .join(', ');

console.log(`✅ Translation catalogs are consistent (${counts})`);
