import { describe, expect, it } from 'vitest';
import { nearest, programsOf, runs, ticks } from './runs.js';

const shot = (at: number, process: string) => ({ at, process });

describe('runs', () => {
	const list = runs(
		[shot(0, 'a'), shot(4000, 'a'), shot(6000, 'b'), shot(7000, 'a'), shot(90_000, 'a')],
		(p) => p.toUpperCase(),
		30_000
	);
	it('joins one program and leaves a gap where nobody was there', () => {
		expect(list).toEqual([
			{ start: 0, end: 6000, program: 'A' },
			{ start: 6000, end: 7000, program: 'B' },
			{ start: 7000, end: 9000, program: 'A' },
			{ start: 90_000, end: 92_000, program: 'A' }
		]);
	});
	it('puts the longest first', () => {
		expect(programsOf([...list, { start: 0, end: 99_000, program: 'C' }])).toEqual(['C', 'A', 'B']);
	});
});

it('finds the picture closest to a moment', () => {
	const list = [10, 20, 40].map((at) => ({ at }));
	expect([0, 14, 16, 31, 99].map((ms) => nearest(list, ms))).toEqual([0, 0, 1, 2, 2]);
	expect(nearest([], 5)).toBe(0);
});

it('marks round clock times', () => {
	const hour = 3_600_000;
	expect(ticks(8.2 * hour, 11 * hour, 6, 0)).toEqual([8.5, 9, 9.5, 10, 10.5, 11].map((h) => h * hour));
	expect(ticks(0, 24 * hour, 5, 0)).toHaveLength(5);
});
