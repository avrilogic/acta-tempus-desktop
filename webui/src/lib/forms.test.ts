import { expect, test } from 'vitest';

const sources = import.meta.glob<string>('/src/**/*.svelte', { query: '?raw', import: 'default', eager: true });

test('lists are never native selects', () => {
	const files = Object.entries(sources);
	expect(files.length).toBeGreaterThan(20);
	expect(files.filter(([, text]) => /<select|native-select/.test(text)).map(([path]) => path)).toEqual([]);
});
