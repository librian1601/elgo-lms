import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: {
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            {
              name: 'vendor-react',
              test: /node_modules\/(react|react-dom|scheduler)\//,
              priority: 30,
            },
            {
              name: 'vendor-router',
              test: /node_modules\/react-router/,
              priority: 25,
            },
            {
              name: 'vendor-query',
              test: /node_modules\/@tanstack\//,
              priority: 20,
            },
          ],
        },
      },
    },
  },
})
