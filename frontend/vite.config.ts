import { defineConfig } from 'vite'
import tailwindcss from '@tailwindcss/vite'
import { fileURLToPath } from 'node:url'

export default defineConfig({
  base: '/',
  plugins: [tailwindcss()],
  build: {
    outDir: fileURLToPath(new URL('../web/dist', import.meta.url)),
    assetsDir: 'music-assets',
    emptyOutDir: true,
    manifest: true,
  },
  test: { environment: 'node', include: ['src/**/*.test.ts', 'src/**/*.test.tsx'] },
})
