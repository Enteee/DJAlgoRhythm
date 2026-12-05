import { mount } from 'svelte';
import App from './App.svelte';
import { init } from './lib/i18n.svelte.js';
import './app.css';

// Before mount, so the first paint is already in the right language and
// documentElement.lang is set before the browser hyphenates anything.
init();

export default mount(App, { target: document.getElementById('app') });
