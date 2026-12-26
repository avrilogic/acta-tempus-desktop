import { localDateKey } from './utils.js';
import { addDays, parseDay } from './time.js';

/** Where things stand in a calendar that has 24 rows on every day, also on the
 * two days on which the clock changes. */

type Span = { start: number; end: number };

/** Monday to Sunday around a day. */
export function weekOf(day: string): string[] {
	const monday = addDays(day, -((parseDay(day).getDay() + 6) % 7));
	return Array.from({ length: 7 }, (_, i) => addDays(monday, i));
}

/** The clock time as hours since midnight, 0 to 24. */
export function hourOf(ms: number, day: Span): number {
	if (ms <= day.start) return 0;
	if (ms >= day.end) return 24;
	const d = new Date(ms);
	return d.getHours() + d.getMinutes() / 60 + d.getSeconds() / 3600;
}

/** The moment of an hour on a day, on a quarter of an hour. */
export function momentOf(hour: number, day: string): number {
	const quarters = Math.min(96, Math.max(0, Math.round(hour * 4)));
	const d = parseDay(day);
	d.setHours(0, quarters * 15, 0, 0);
	return d.getTime();
}

/** What a click on a free place offers: an hour, less where something begins
 * or now comes sooner. null: nothing fits there. */
export function freeAt(hour: number, day: string, taken: readonly Span[], now: number): Span | null {
	const clicked = momentOf(Math.floor(hour * 4) / 4, day);
	const before = taken.filter((t) => t.start <= clicked).map((t) => t.end);
	const start = Math.max(clicked, ...before);
	const after = taken.filter((t) => t.start > start).map((t) => t.start);
	const end = Math.min(start + 3_600_000, now, ...after);
	return localDateKey(new Date(start)) === day && end - start >= 60_000 ? { start, end } : null;
}

/** Lanes for what overlaps, so that nothing hides behind something else. */
export function lanes<T extends Span>(list: readonly T[]): { item: T; lane: number; of: number }[] {
	const out: { item: T; lane: number; of: number }[] = [];
	let group: typeof out = [];
	let end = -Infinity;
	const close = () => {
		const of = Math.max(0, ...group.map((g) => g.lane)) + 1;
		out.push(...group.map((g) => ({ ...g, of })));
		group = [];
	};
	for (const item of [...list].sort((a, b) => a.start - b.start)) {
		if (item.start >= end) close();
		let lane = 0;
		while (group.some((g) => g.lane === lane && g.item.end > item.start)) lane++;
		group.push({ item, lane, of: 1 });
		end = group.length === 1 ? item.end : Math.max(end, item.end);
	}
	close();
	return out;
}
