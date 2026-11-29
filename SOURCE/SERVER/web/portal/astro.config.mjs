import { defineConfig } from 'astro/config';
import { fileURLToPath } from 'node:url';
import { generatedCatalog, portalCache, portalDist } from './build-paths.mjs';

export default defineConfig({
  output: 'static',
  outDir: fileURLToPath(portalDist),
  cacheDir: fileURLToPath(portalCache),
  trailingSlash: 'always',
  build: { inlineStylesheets: 'never' },
  vite: {
    build: { assetsInlineLimit: 0 },
    server: {
      fs: { allow: [fileURLToPath(new URL('.', import.meta.url)), fileURLToPath(generatedCatalog)] },
      proxy: {
        '/api/player': { target: 'http://127.0.0.1:8083', changeOrigin: false },
        '/api': { target: 'http://127.0.0.1:8082', changeOrigin: false },
      },
    },
  },
});
