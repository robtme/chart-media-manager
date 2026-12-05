import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import wails from '@wailsio/runtime/plugins/vite'
import { writeFileSync } from 'node:fs'
import path from 'node:path'
import { defineConfig } from 'vite'

export default defineConfig({
    plugins: [
        react(),
        tailwindcss(),
        // Converts typed custom event payloads (Go RegisterEvent) into their generated model classes.
        wails('./bindings'),
        // Vite empties dist/ on build, but Go's //go:embed needs the tracked placeholder to exist.
        { closeBundle: () => writeFileSync('dist/.gitkeep', ''), name: 'keep-dist-placeholder' },
    ],
    resolve: {
        alias: {
            '@assets': path.resolve(import.meta.dirname, './src/assets'),
            '@components': path.resolve(import.meta.dirname, './src/components'),
            '@context': path.resolve(import.meta.dirname, './src/context'),
            '@layouts': path.resolve(import.meta.dirname, './src/layouts'),
            '@pages': path.resolve(import.meta.dirname, './src/pages'),
            '@utils': path.resolve(import.meta.dirname, './src/utils'),
            '@wails': path.resolve(import.meta.dirname, './bindings/github.com/robtme/chart-media-manager'),
        },
    },
    // Wails' dev proxy dials IPv4 127.0.0.1; Vite's default "localhost" can bind to [::1] only.
    server: { host: '127.0.0.1' },
})
