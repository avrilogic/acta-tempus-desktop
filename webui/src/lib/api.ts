/** The program's own interface, see internal/api. Times are Unix milliseconds. */

export type Recorder = {
	mode: 'recording' | 'paused' | 'idle' | 'schedule' | 'error';
	session: number;
	error?: string;
};
export type Storage = { count: number; bytes: number };
export type Status = { version: string; recorder: Recorder; storage: Storage };

export type Part = { program: string; title: string; seconds: number };
export type Block = {
	start: number;
	end: number;
	topic: string;
	activeSeconds: number;
	parts: Part[];
	pattern: string;
	ruleId: number;
	projectId: string;
	project: string;
	activityId: string;
	description: string;
};
export type Entry = {
	id: string;
	start: number;
	end: number;
	project: string;
	customer: string;
	activity: string;
	description: string;
	mine: boolean;
	timer: boolean;
};
export type Stretch = { start: number; end: number; program: string };
export type Day = {
	day: string;
	start: number;
	end: number;
	activeSeconds: number;
	timeline: Stretch[];
	blocks: Block[];
	entries: Entry[];
	connected: boolean;
	writable: boolean;
	actaError: string;
};

export type Shot = { id: number; at: number; title: string; process: string };
export type Program = { process: string; name: string; color: number; icon: boolean };
/** A picture to go with an entry; w 0 means all of it. */
export type Pin = {
	id: number;
	shotId: number;
	at: number;
	x: number;
	y: number;
	w: number;
	h: number;
	entryId: string;
};
export type DayCount = { day: string; count: number };
export type Sum = { name: string; seconds: number };
export type Stats = { seconds: number; programs: Sum[]; topics: Sum[]; days: Sum[] };

export type Config = {
	intervalSeconds: number;
	outputDir: string;
	jpegQuality: number;
	monitors: number[];
	changeThreshold: number;
	stitchMonitors: boolean;
	scaleFactor: number;
	idleTimeoutMinutes: number;
	retentionDays: number;
	scheduleEnabled: boolean;
	scheduleDays: number[];
	scheduleFrom: string;
	scheduleTo: string;
	activityRetentionDays: number;
	blockGapMinutes: number;
	blockMinMinutes: number;
	actaUrl: string;
};

export type Acta = {
	url: string;
	hasKey: boolean;
	who: {
		person: { name: string; initials: string };
		organisation: { name: string };
		rights: string[];
		key: { name: string; expiresAt: string };
	} | null;
	canBook: boolean;
	error: string;
};
export type Project = { id: string; title: string; customer: string | null; status: string };
export type Activity = { id: string; name: string };
export type Catalog = { projects: Project[]; activities: Activity[] };
export type Rule = {
	id: number;
	field: 'title' | 'process';
	pattern: string;
	projectId: string;
	project: string;
	activityId: string;
	description: string;
};
export type LogLine = { at: number; msg: string };

/** An answer other than 200, with the message for the person. */
export class ApiError extends Error {
	constructor(
		message: string,
		readonly status: number
	) {
		super(message);
	}

	/** ActaTempus said no; the same request would get the same answer. */
	get refused() {
		return this.status === 409;
	}
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
	const answer = await fetch(`/api/${path}`, {
		method,
		headers: method === 'GET' ? undefined : { 'Content-Type': 'application/json' },
		body: method === 'GET' ? undefined : JSON.stringify(body ?? {})
	});
	const data = await answer.json().catch(() => ({}));
	if (!answer.ok) throw new ApiError(data.error ?? `Fehler ${answer.status}`, answer.status);
	return data as T;
}

const query = (params: Record<string, string>) => new URLSearchParams(params).toString();

export const api = {
	status: () => call<Status>('GET', 'status'),
	pause: (paused: boolean) => call<Recorder>('POST', 'pause', { paused }),

	day: (day: string) => call<Day>('GET', `day?${query({ day })}`),
	days: (q: string) => call<DayCount[]>('GET', `days?${query({ q })}`),
	shots: (day: string, q: string) => call<Shot[]>('GET', `shots?${query({ day, q })}`),
	image: (id: number) => `/api/shots/${id}/image`,
	programs: () => call<Program[]>('GET', 'programs'),
	icon: (process: string) => `/api/programs/icon?${query({ process })}`,

	pins: (day: string) => call<Pin[]>('GET', `pins?${query({ day })}`),
	pin: (shotId: number, cut: { x: number; y: number; w: number; h: number } | null) =>
		call('POST', 'pins', { shotId, ...cut }),
	unpin: (id: number) => call('DELETE', `pins/${id}`),
	pinImage: (id: number) => `/api/pins/${id}/image`,
	uploadPin: (id: number, entryId: string) => call('POST', `pins/${id}/upload`, { entryId }),
	stats: (from: string, to: string) => call<Stats>('GET', `stats?${query({ from, to })}`),

	config: () => call<Config>('GET', 'config'),
	saveConfig: (config: Config) =>
		call<{ config: Config; restart: boolean }>('PUT', 'config', config),
	autostart: () => call<{ enabled: boolean }>('GET', 'autostart'),
	setAutostart: (enabled: boolean) => call('PUT', 'autostart', { enabled }),
	pickFolder: () => call<{ folder: string }>('POST', 'folder/pick'),
	openFolder: () => call('POST', 'folder/open'),

	cleanupPreview: (from: string, to: string) =>
		call<Storage>('GET', `cleanup?${query({ from, to })}`),
	cleanup: (from: string, to: string, times: boolean) =>
		call<{ deleted: number }>('POST', 'cleanup', { from, to, times }),
	vacuum: () => call<Storage>('POST', 'vacuum'),
	exportZip: () => call('POST', 'export'),
	logs: () => call<LogLine[]>('GET', 'logs'),
	clearLogs: () => call('DELETE', 'logs'),

	rules: () => call<Rule[]>('GET', 'rules'),
	saveRule: (rule: Omit<Rule, 'id'>) => call<Rule[]>('POST', 'rules', rule),
	deleteRule: (id: number) => call<Rule[]>('DELETE', `rules/${id}`),

	acta: () => call<Acta>('GET', 'acta'),
	connect: (url: string, key: string) => call<Acta>('PUT', 'acta', { url, key }),
	disconnect: () => call('DELETE', 'acta'),
	catalog: (fresh = false) => call<Catalog>('GET', `acta/catalog${fresh ? '?fresh=1' : ''}`),
	book: (entry: {
		requestId: string;
		start: number;
		end: number;
		projectId: string;
		activityId: string;
		description: string;
	}) => call<{ id: string }>('POST', 'acta/entries', entry),
	unbook: (id: string) => call('DELETE', `acta/entries/${encodeURIComponent(id)}`)
};

export const message = (e: unknown) =>
	e instanceof ApiError ? e.message : 'Das Programm antwortet nicht.';
