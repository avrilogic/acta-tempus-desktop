/** The program's own interface, see internal/api. Times are Unix milliseconds. */

export type Recorder = {
	mode: 'recording' | 'paused' | 'idle' | 'schedule' | 'error';
	session: number;
	error?: string;
};
export type Storage = { count: number; bytes: number };
export type Status = { version: string; recorder: Recorder; storage: Storage };

export type Part = { program: string; title: string; seconds: number };
/** What a stretch probably was, going by earlier bookings. */
export type Suggestion = {
	/** Only a high one is filled in; an unclear one names nothing. */
	sure: 'high' | 'maybe' | 'unclear';
	projectId: string;
	project: string;
	activityId: string;
	activity: string;
	reasons: string[];
};
export type Block = {
	start: number;
	end: number;
	topic: string;
	activeSeconds: number;
	parts: Part[];
	pattern: string;
	ruleId: number;
	/** What the rule found. */
	ruleText: string;
	/** A rule says that nobody books this. */
	private: boolean;
	projectId: string;
	project: string;
	activityId: string;
	description: string;
	/** null with a rule, and as long as nothing was ever booked. */
	suggestion: Suggestion | null;
};
/** What one works on. */
export type Task = {
	projectId: string;
	project: string;
	activityId: string;
	activity: string;
	description: string;
};
export type Entry = Task & {
	id: string;
	start: number;
	end: number;
	customer: string;
	mine: boolean;
	timer: boolean;
	/** The number of what ActaTempus does not have yet, or 0. */
	waiting: number;
	problem: string;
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

export type CalendarDay = {
	day: string;
	start: number;
	end: number;
	timeline: Stretch[];
	activeSeconds: number;
	writable: boolean;
};
export type Calendar = {
	days: CalendarDay[];
	entries: Entry[];
	connected: boolean;
	actaError: string;
	missing: boolean;
};

/** Something that has yet to go to ActaTempus. */
export type Waiting = Task & {
	id: number;
	kind: 'entry' | 'start' | 'stop' | 'text' | 'clock_in' | 'clock_out';
	start: number;
	end: number;
	problem: string;
};
export type Timer = Task & {
	start: number;
	/** Where counting begins: start, later by the pauses. */
	from: number;
	paused: boolean;
	elapsedMs: number;
	problem: string;
};
export type ClockState = {
	connected: boolean;
	online: boolean;
	error: string;
	/** The key does not work any more: one has to sign in again. */
	expired: boolean;
	canBook: boolean;
	canClock: boolean;
	timer: Timer | null;
	/** A timer runs in another organisation. */
	elsewhere: boolean;
	/** Where working time comes from. */
	mode: 'entries' | 'clock' | '';
	clock: { in: boolean; since: number; doneMs: number; unresolved: boolean } | null;
	bookedMs: number;
	lastEnd: number;
	waiting: Waiting[];
	recent: Task[];
};
/** A task as a page sends it; the program knows the names. */
export type Chosen = { projectId: string; activityId: string; description: string };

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
	/** The key came from signing in, nobody ever saw it. */
	signedIn: boolean;
	who: {
		person: { name: string; initials: string };
		organisation: { name: string };
		rights: string[];
		key: { name: string; expiresAt: string };
	} | null;
	canBook: boolean;
	error: string;
	/** The key does not work any more. */
	expired: boolean;
};
/** How far signing in in the browser is. */
export type SignIn = {
	phase: 'idle' | 'waiting' | 'done' | 'failed';
	error: string;
	/** This server only takes a key made by hand. */
	keyOnly: boolean;
	/** Where the page is, when the browser may not have opened. */
	address: string;
};
/** Whether agents may read the day from this computer. */
export type Share = {
	on: boolean;
	/** The person said yes or no for this connection. */
	asked: boolean;
	last: { at: number; by: string; day: string } | null;
	/** Why no question arrives. */
	problem: string;
};
export type Project = { id: string; title: string; customer: string | null; status: string };
export type Activity = { id: string; name: string };
export type Catalog = { projects: Project[]; activities: Activity[] };
export type Rule = {
	id: number;
	field: 'title' | 'process';
	pattern: string;
	/** Not when the title has this. */
	unless: string;
	/** Goes before the other rules. */
	first: boolean;
	/** Nobody books this, and no agent hears of it. */
	private: boolean;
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
	changeRule: (id: number, rule: Omit<Rule, 'id'>) => call<Rule[]>('PUT', `rules/${id}`, rule),
	deleteRule: (id: number) => call<Rule[]>('DELETE', `rules/${id}`),

	calendar: (from: string, to: string) => call<Calendar>('GET', `calendar?${query({ from, to })}`),
	clock: () => call<ClockState>('GET', 'clock'),
	/** at 0 is now. */
	startTimer: (task: Chosen, at = 0) =>
		call<ClockState>('POST', 'clock/start', {
			projectId: task.projectId,
			activityId: task.activityId,
			description: task.description,
			at
		}),
	stopTimer: (at = 0) => call<ClockState>('POST', 'clock/stop', { at }),
	describeTimer: (description: string) => call<ClockState>('POST', 'clock/text', { description }),
	clockIn: () => call<ClockState>('POST', 'clock/in'),
	clockOut: () => call<ClockState>('POST', 'clock/out'),
	sync: () => call<ClockState>('POST', 'clock/sync'),
	correct: (id: number, entry: Chosen & { start: number; end: number }) =>
		call<ClockState>('PUT', `waiting/${id}`, entry),
	retry: (id: number) => call<ClockState>('POST', `waiting/${id}/retry`),
	discard: (id: number) => call<ClockState>('DELETE', `waiting/${id}`),
	openActa: () => call('POST', 'acta/open'),

	acta: () => call<Acta>('GET', 'acta'),
	connect: (url: string, key: string) => call<Acta>('PUT', 'acta', { url, key }),
	disconnect: () => call('DELETE', 'acta'),
	signInState: () => call<SignIn>('GET', 'acta/signin'),
	/** Opens the browser. Without an address it is the one of the settings. */
	signIn: (url = '') => call<SignIn>('POST', 'acta/signin', { url }),
	reopenSignIn: () => call<SignIn>('POST', 'acta/signin/open'),
	cancelSignIn: () => call<SignIn>('DELETE', 'acta/signin'),
	share: () => call<Share>('GET', 'acta/share'),
	setShare: (on: boolean) => call<Share>('PUT', 'acta/share', { on }),
	catalog: (fresh = false) => call<Catalog>('GET', `acta/catalog${fresh ? '?fresh=1' : ''}`),
	/** An empty id: the booking waits for a connection. */
	book: (entry: Chosen & { requestId: string; start: number; end: number; pictures: boolean }) => call<{ id: string }>('POST', 'acta/entries', entry),
	unbook: (id: string) => call('DELETE', `acta/entries/${encodeURIComponent(id)}`)
};

export const message = (e: unknown) =>
	e instanceof ApiError ? e.message : 'Das Programm antwortet nicht.';
