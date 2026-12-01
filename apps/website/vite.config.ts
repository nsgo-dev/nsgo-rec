import { tanstackStart } from '@tanstack/react-start/plugin/vite'
import tailwindcss from '@tailwindcss/vite'
import viteReact from '@vitejs/plugin-react'
import { defineConfig } from 'vite'
import { LANGS } from './src/i18n/langs'

// Every route is prerendered to static HTML in dist/client, which the website workflow publishes to GitHub Pages.
export default defineConfig({
  server: { port: 3000 },
  plugins: [
    tailwindcss(),
    tanstackStart({
      prerender: {
        enabled: true,
        crawlLinks: true,
        failOnError: true,
      },
      pages: [
        // One page per language: / for English, /zh/, /ja/, /pt-br/, ... for the rest.
        ...LANGS.map((l) => ({ path: l.path })),
        // GitHub Pages serves 404.html for every path it does not know. It is rendered from a two-segment path, which only the catch-all route matches (a single segment would be read as a language).
        { path: '/404/page/', prerender: { enabled: true, outputPath: '/404.html', crawlLinks: false } },
      ],
    }),
    viteReact(),
  ],
})
