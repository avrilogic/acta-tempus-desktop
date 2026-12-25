import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vitest/config';

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			preprocess: vitePreprocess(),
			// A pure SPA: the program serves build/ and falls back to index.html.
			adapter: adapter({ pages: 'build', assets: 'build', fallback: 'index.html', strict: true })
		})
	],
	server: {
		host: '127.0.0.1',
		// `go run ./cmd/dvr-dev` listens there.
		proxy: { '/api/': { target: 'http://127.0.0.1:8830', changeOrigin: true } }
	},
	test: { include: ['src/**/*.test.ts'] }
});
