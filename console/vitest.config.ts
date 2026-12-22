/// <reference types="vitest" />
import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/__tests__/setup.tsx'],
    include: ['src/**/*.{test,spec}.{ts,tsx}'],
    coverage: {
      provider: 'v8',
      reporter: ['text', 'json', 'html'],
      include: ['src/**/*.{ts,tsx}'],
      exclude: ['src/**/*.{test,spec}.{ts,tsx}', 'src/vite-env.d.ts', 'src/__tests__/**/*']
    }
  },
  resolve: {
    alias: [
      // Resolve both dynamic imports and vi.mock calls to the compiled catalog.
      { find: /^(.*\/locales\/[^/]+)\.po(?:\?import)?$/, replacement: '$1.js' },
      { find: '@', replacement: '/src' }
    ],
    mainFields: ['module', 'jsnext:main', 'jsnext', 'main']
  }
})
