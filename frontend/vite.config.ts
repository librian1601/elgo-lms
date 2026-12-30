import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig, loadEnv } from 'vite'

// https://vite.dev/config/
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const devHost = env['DEV_HOST']?.trim()
  const devAllowedHosts = env['DEV_ALLOWED_HOSTS']
    ?.split(',')
    .map((host) => host.trim())
    .filter((host) => host.length > 0)

  return {
    plugins: [react(), tailwindcss()],
    server: {
      ...(devHost ? { host: devHost } : {}),
      ...(devAllowedHosts && devAllowedHosts.length > 0 ? { allowedHosts: devAllowedHosts } : {}),
    },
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
              {
                // Loaded with the editors that need it, never up front.
                name: 'vendor-dnd',
                test: /node_modules\/@dnd-kit\//,
                priority: 15,
              },
            ],
          },
        },
      },
    },
  }
})
