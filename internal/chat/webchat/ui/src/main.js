import { mount } from 'svelte';
import App from './App.svelte';
import Screen from './Screen.svelte';
import { CYCLE, i18n, init } from './lib/i18n.svelte.js';
import './app.css';

// Before mount, so the first paint is already in the right language and
// documentElement.lang is set before the browser hyphenates anything.
init();

// /chat/screen is the read-only big-screen view of the same room. The server
// serves one shell for every /chat page, so the choice is made here.
const isScreen = window.location.pathname.replace(/\/+$/, '') === '/chat/screen';

// A wall is read by a whole room, not one person, so it rotates through every
// language rather than settling on the kiosk browser's. Not remembered as a
// choice: the admin chat opened from the same browser keeps its own language.
if (isScreen) {
  i18n.use(CYCLE, { source: 'screen' });
}

export default mount(isScreen ? Screen : App, { target: document.getElementById('app') });
