import { tanstackStart } from '@tanstack/react-start/plugin/vite'
import tailwindcss from '@tailwindcss/vite'
import viteReact from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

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
        { path: '/' },
        { path: '/zh/' },
        // GitHub Pages serves 404.html for every path it does not know.
        { path: '/404', prerender: { enabled: true, outputPath: '/404.html', crawlLinks: false } },
      ],
    }),
    viteReact(),
  ],
})
