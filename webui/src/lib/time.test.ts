import { describe, expect, it } from 'vitest';
import { addDays, atClock, clock, endClock, hours, isDay, parseDay } from './time.js';

describe('days', () => {
	it('steps over month and year ends', () => {
		expect(addDays('2026-12-31', 1)).toBe('2027-01-01');
		expect(addDays('2026-03-01', -1)).toBe('2026-02-28');
	});
	it('steps over the change to summer time', () => {
		expect(addDays('2026-03-28', 1)).toBe('2026-03-29');
		expect(addDays('2026-03-29', 1)).toBe('2026-03-30');
	});
	it('knows which days exist', () => {
		expect(isDay('2026-02-28')).toBe(true);
		expect(isDay('2026-02-30')).toBe(false);
		expect(isDay('')).toBe(false);
	});
});

describe('clock times', () => {
	it('goes back and forth', () => {
		expect(clock(atClock('2026-12-24', '9:05')!)).toBe('09:05');
	});
	it('takes 24:00 as the end of the day', () => {
		const end = parseDay('2026-12-25').getTime();
		expect(atClock('2026-12-24', '24:00')).toBe(end);
		expect(endClock(end, end)).toBe('24:00');
	});
	it('refuses what is no time', () => {
		for (const text of ['', '9', '24:01', '12:60', '9.30']) expect(atClock('2026-12-24', text)).toBeNull();
	});
	it('rounds durations to minutes', () => {
		expect(hours(3599)).toBe('1:00');
		expect(hours(65 * 60)).toBe('1:05');
	});
});
