import { mount } from 'svelte';
import App from './App.svelte';
import Screen from './Screen.svelte';
import { init } from './lib/i18n.svelte.js';
import './app.css';

// Before mount, so the first paint is already in the right language and
// documentElement.lang is set before the browser hyphenates anything.
init();

// /chat/screen is the read-only big-screen view of the same room. The server
// serves one shell for every /chat page, so the choice is made here.
const isScreen = window.location.pathname.replace(/\/+$/, '') === '/chat/screen';

export default mount(isScreen ? Screen : App, { target: document.getElementById('app') });
