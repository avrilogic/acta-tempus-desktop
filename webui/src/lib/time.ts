import { formatDateLong, localDateKey } from '#lib/utils.js';

const pad = (n: number) => String(n).padStart(2, '0');

export const today = () => localDateKey(new Date());

/** Midnight of a day YYYY-MM-DD, local time. */
export function parseDay(day: string): Date {
	const [y, m, d] = day.split('-').map(Number);
	return new Date(y, m - 1, d);
}

/** Whether the text is a day that exists. */
export const isDay = (day: string) =>
	/^\d{4}-\d{2}-\d{2}$/.test(day) && localDateKey(parseDay(day)) === day;

export function addDays(day: string, n: number): string {
	const d = parseDay(day);
	d.setDate(d.getDate() + n);
	return localDateKey(d);
}

export const dayLabel = (day: string) => formatDateLong(parseDay(day));

/** 09:05 */
export function clock(ms: number): string {
	const d = new Date(ms);
	return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function clockSeconds(ms: number): string {
	return `${clock(ms)}:${pad(new Date(ms).getSeconds())}`;
}

/** The end of a day reads 24:00, not 00:00. */
export const endClock = (ms: number, dayEnd: number) => (ms === dayEnd ? '24:00' : clock(ms));

/** The moment of a clock time on a day, or null when the text is no time. */
export function atClock(day: string, text: string): number | null {
	const m = /^(\d{1,2}):(\d{2})$/.exec(text.trim());
	if (!m) return null;
	const [h, min] = [Number(m[1]), Number(m[2])];
	if (min > 59 || h > 24 || (h === 24 && min > 0)) return null;
	const d = parseDay(day);
	d.setHours(h, min, 0, 0);
	return d.getTime();
}

/** 1:05 h */
export function hours(seconds: number): string {
	const min = Math.round(seconds / 60);
	return `${Math.floor(min / 60)}:${pad(min % 60)}`;
}

export function bytes(n: number): string {
	if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`;
	const mb = n / 1024 / 1024;
	const [value, unit] = mb < 1024 ? [mb, 'MB'] : [mb / 1024, 'GB'];
	return `${value.toLocaleString('de-DE', { maximumFractionDigits: 1 })} ${unit}`;
}

export const count = (n: number) => n.toLocaleString('de-DE');
