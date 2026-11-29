import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';

// Present mainly so vite-plugin-svelte stops warning about a missing config.
// vitePreprocess enables the modern CSS pipeline inside <style> blocks.
export default {
  preprocess: vitePreprocess(),
};
