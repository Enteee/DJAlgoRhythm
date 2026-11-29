import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vite';

// The bundle is embedded into the Go binary from ../public, and served under
// /chat, so every asset URL has to carry that prefix.
//
// emptyOutDir is off on purpose: ../public holds a committed .gitkeep that
// //go:embed depends on, and Vite would delete it. `make build-frontend`
// clears the stale build output instead.
export default defineConfig({
  plugins: [svelte()],
  base: '/chat/',
  build: {
    outDir: '../public',
    emptyOutDir: false,
    assetsDir: 'assets',
    // One CSS and one JS file keep the embedded asset list predictable.
    rollupOptions: {
      output: {
        entryFileNames: 'assets/[name]-[hash].js',
        chunkFileNames: 'assets/[name]-[hash].js',
        assetFileNames: 'assets/[name]-[hash][extname]',
      },
    },
  },
  server: {
    // `pnpm dev` proxies to a locally running DJAlgoRhythm so the UI can be
    // iterated on without rebuilding the Go binary.
    proxy: {
      '/chat/ws': { target: 'ws://127.0.0.1:8080', ws: true },
      '/join': 'http://127.0.0.1:8080',
    },
  },
});
