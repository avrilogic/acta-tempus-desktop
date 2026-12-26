import { describe, expect, it } from 'vitest';
import { freeAt, hourOf, lanes, momentOf, weekOf } from './calendar.js';

const at = (h: number, m = 0) => new Date(2026, 11, 22, h, m).getTime();
const day = { start: at(0), end: at(24) };

describe('calendar', () => {
	it('begins the week on Monday', () => {
		expect(weekOf('2026-12-27')[0]).toBe('2026-12-21');
		expect(weekOf('2026-12-21')[6]).toBe('2026-12-27');
	});
	it('places clock times', () => {
		expect(hourOf(at(9, 30), day)).toBe(9.5);
		expect(hourOf(at(24), day)).toBe(24);
		expect(hourOf(at(-3), day)).toBe(0);
		expect(momentOf(9.6, '2026-12-22')).toBe(at(9, 30));
	});
	it('keeps the clock time on the day of the change to summer time', () => {
		const start = new Date(2026, 2, 29).getTime();
		const spring = { start, end: new Date(2026, 2, 30).getTime() };
		expect(hourOf(new Date(2026, 2, 29, 8).getTime(), spring)).toBe(8);
		expect(momentOf(8, '2026-03-29')).toBe(new Date(2026, 2, 29, 8).getTime());
	});
	it('offers the free time around a click', () => {
		const taken = [
			{ start: at(9), end: at(10, 10) },
			{ start: at(10, 40), end: at(12) }
		];
		expect(freeAt(10.1, '2026-12-22', taken, at(18))).toEqual({ start: at(10, 10), end: at(10, 40) });
		expect(freeAt(14.2, '2026-12-22', taken, at(18))).toEqual({ start: at(14), end: at(15) });
		expect(freeAt(17.8, '2026-12-22', taken, at(18))).toEqual({ start: at(17, 45), end: at(18) });
		expect(freeAt(19, '2026-12-22', taken, at(18))).toBeNull();
	});
	it('puts what overlaps side by side', () => {
		const a = { start: at(9), end: at(11) };
		const b = { start: at(10), end: at(12) };
		const c = { start: at(12), end: at(13) };
		expect(lanes([c, b, a])).toEqual([
			{ item: a, lane: 0, of: 2 },
			{ item: b, lane: 1, of: 2 },
			{ item: c, lane: 0, of: 1 }
		]);
	});
});
