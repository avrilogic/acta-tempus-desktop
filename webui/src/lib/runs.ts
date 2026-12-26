/** What the recordings of a day tell about the programs in front. */

export type Run = { start: number; end: number; program: string };

/** A picture that nothing follows stands for this long. */
const alone = 2000;

/** Joins pictures of one program. A picture counts until the next one, unless
 * that is more than maxGap away: then nobody was there. */
export function runs(
	shots: readonly { at: number; process: string }[],
	name: (process: string) => string,
	maxGap: number
): Run[] {
	const out: Run[] = [];
	for (const [i, shot] of shots.entries()) {
		const next = shots[i + 1]?.at;
		const end = next !== undefined && next - shot.at <= maxGap ? next : shot.at + alone;
		const program = name(shot.process);
		const last = out.at(-1);
		if (last?.program === program && last.end >= shot.at) last.end = end;
		else out.push({ start: shot.at, end, program });
	}
	return out;
}

/** The programs of some stretches, the longest first. */
export function programsOf(list: readonly Run[]): string[] {
	const times = new Map<string, number>();
	for (const r of list) times.set(r.program, (times.get(r.program) ?? 0) + r.end - r.start);
	return [...times].sort((a, b) => b[1] - a[1]).map(([program]) => program);
}

/** The index of the picture closest to a moment. */
export function nearest(shots: readonly { at: number }[], ms: number): number {
	let [low, high] = [0, shots.length - 1];
	while (low < high) {
		const mid = (low + high) >> 1;
		if (shots[mid].at < ms) low = mid + 1;
		else high = mid;
	}
	return low > 0 && ms - shots[low - 1].at <= shots[low].at - ms ? low - 1 : low;
}

const minute = 60_000;
const steps = [1, 2, 5, 10, 15, 30, 60, 120, 180, 360, 720].map((n) => n * minute);

/** Round clock times between two moments, at most so many. origin is
 * midnight. */
export function ticks(from: number, to: number, most: number, origin: number): number[] {
	const step = steps.find((s) => (to - from) / s <= most) ?? steps[steps.length - 1];
	const out = [];
	for (let t = origin + Math.ceil((from - origin) / step) * step; t <= to; t += step) out.push(t);
	return out;
}
