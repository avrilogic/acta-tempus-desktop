/** Stretches the person does not want to book, per day. Only this computer
 * needs to know, so they live in the window's own storage. */
export type Hidden = { start: number; end: number };

const key = (day: string) => `hidden:${day}`;

export function loadHidden(day: string): Hidden[] {
	try {
		const list = JSON.parse(localStorage.getItem(key(day)) ?? '[]');
		return Array.isArray(list) ? list : [];
	} catch {
		return [];
	}
}

export function saveHidden(day: string, list: Hidden[]) {
	if (list.length) localStorage.setItem(key(day), JSON.stringify(list));
	else localStorage.removeItem(key(day));
}

/** A block that grew since then shows again. */
export const isHidden = (block: Hidden, list: Hidden[]) =>
	list.some((h) => block.start >= h.start && block.end <= h.end);
