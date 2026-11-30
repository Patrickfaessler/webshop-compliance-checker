import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// The shop is served under different prefixes (/roesterei/ locally and on GitHub Pages,
// / on roesterei.<domain>), so the build uses relative asset paths and the router
// derives its basename at runtime (src/base.js). scripts/static-routes.mjs then
// copies index.html into every route folder so deep links work on a plain file server.
export default defineConfig({
  plugins: [react()],
  base: './',
  build: {
    outDir: '../site/roesterei',
    emptyOutDir: true,
  },
})
