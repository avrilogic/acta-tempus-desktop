<!-- What one did: the time at the computer beside what is booked, a day or a
	week. A click on a free place books it. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { replaceState } from '$app/navigation';
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import { LinkSquare02Icon, PlusSignIcon } from '@hugeicons/core-free-icons';
	import { toast } from 'svelte-sonner';
	import { api, message, type Calendar, type CalendarDay, type Entry } from '#lib/api.js';
	import { freeAt, hourOf, lanes, momentOf, weekOf } from '#lib/calendar.js';
	import { theClock } from '#lib/clock.svelte.js';
	import DayNav from '#lib/components/DayNav.svelte';
	import EntryDialog, { type Draft } from '#lib/components/EntryDialog.svelte';
	import EntryInfo from '#lib/components/EntryInfo.svelte';
	import SignInNotice from '#lib/components/SignInNotice.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { programs } from '#lib/programs.svelte.js';
	import { clock, dayLabel, endClock, hours, isDay, parseDay, today } from '#lib/time.js';
	import { WEEKDAYS_DE } from '#lib/utils.js';

	const viewKey = 'calendar-view';

	let day = $state(today());
	let view = $state<'day' | 'week'>('week');
	let data = $state.raw<Calendar | null>(null);
	let error = $state('');
	let draft = $state<Draft | null>(null);
	let looking = $state<Entry | null>(null);
	let scroller = $state<HTMLElement>();

	/** Height of an hour. */
	const row = $derived(view === 'day' ? 60 : 46);
	const shown = $derived(view === 'day' ? [day] : weekOf(day));

	async function load() {
		const asked = shown;
		try {
			const fresh = await api.calendar(asked[0], asked[asked.length - 1]);
			if (asked[0] !== shown[0] || asked.length !== shown.length) return; // the person moved on
			const first = data === null;
			data = fresh;
			error = '';
			if (first) requestAnimationFrame(toStart);
		} catch (e) {
			if (asked[0] === shown[0]) error = message(e);
		}
	}

	/** Shows the first thing of the days, or the morning. */
	function toStart() {
		if (!data || !scroller) return;
		const first = data.days.flatMap((d) =>
			[...d.timeline, ...on(d)].filter((s) => s.end > d.start).map((s) => hourOf(s.start, d))
		);
		scroller.scrollTop = Math.max(0, Math.min(8, ...first) - 0.5) * row;
	}

	function show(next: string, how = view) {
		[day, view, data] = [next, how, null];
		localStorage.setItem(viewKey, how);
		replaceState(`?day=${next}`, {});
		load();
	}

	onMount(() => {
		const asked = page.url.searchParams.get('day') ?? '';
		if (isDay(asked)) day = asked;
		if (localStorage.getItem(viewKey) === 'day') view = 'day';
		load();
		const timer = setInterval(() => {
			if (shown.includes(today()) && document.visibilityState === 'visible') load();
		}, 60_000);
		return () => clearInterval(timer);
	});

	let seen = theClock.changes;
	$effect(() => {
		if (theClock.changes === seen) return;
		seen = theClock.changes;
		load();
	});

	const on = (d: CalendarDay) => data?.entries.filter((e) => e.start < d.end && e.end > d.start) ?? [];
	const booked = (d: CalendarDay) =>
		on(d).reduce((s, e) => s + (Math.min(e.end, d.end) - Math.max(e.start, d.start)) / 1000, 0);
	const box = (s: { start: number; end: number }, d: CalendarDay) => {
		const top = hourOf(s.start, d) * row;
		return { top, height: hourOf(s.end, d) * row - top };
	};
	const canBook = (d: CalendarDay) => d.writable && d.start <= theClock.now;

	// A free place: a click offers an hour, drawing sets the time.
	let drawn = $state<{ day: string; from: number; to: number } | null>(null);
	const hourAt = (e: PointerEvent) => {
		const lane = e.currentTarget as HTMLElement;
		return Math.min(24, Math.max(0, (e.clientY - lane.getBoundingClientRect().top) / row));
	};

	function down(e: PointerEvent, d: CalendarDay) {
		if (e.button !== 0 || e.target !== e.currentTarget || !canBook(d)) return;
		(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
		const hour = hourAt(e);
		drawn = { day: d.day, from: hour, to: hour };
	}
	function move(e: PointerEvent) {
		if (drawn) drawn.to = hourAt(e);
	}
	function up(d: CalendarDay) {
		if (!drawn) return;
		const [from, to] = [Math.min(drawn.from, drawn.to), Math.max(drawn.from, drawn.to)];
		drawn = null;
		const span =
			to - from < 0.2
				? freeAt(from, d.day, on(d), theClock.now)
				: { start: momentOf(from, d.day), end: Math.min(momentOf(to, d.day), theClock.now) };
		if (span) draft = { day: d.day, dayEnd: d.end, ...span };
	}

	function add() {
		const d = data?.days.find((x) => x.day === day) ?? data?.days[0];
		if (!d) return;
		const end = Math.min(d.end, theClock.now);
		const last = Math.max(d.start, ...on(d).map((e) => e.end));
		const start = d.day === today() && last > d.start && last < end ? last : Math.max(d.start, end - 3_600_000);
		draft = { day: d.day, dayEnd: d.end, start, end };
	}

	function open(entry: Entry, d: CalendarDay) {
		const op = theClock.state?.waiting.find((w) => w.id === entry.waiting);
		if (entry.waiting && op?.kind === 'entry')
			draft = {
				day: d.day,
				dayEnd: d.end,
				start: entry.start,
				end: entry.end,
				task: entry,
				waiting: entry.waiting,
				problem: entry.problem
			};
		else looking = entry;
	}

	async function openActa() {
		try {
			await api.openActa();
		} catch (e) {
			toast.error(message(e));
		}
	}

	const heading = $derived.by(() => {
		if (view === 'day') return dayLabel(day);
		const [from, to] = [parseDay(shown[0]), parseDay(shown[6])];
		const text = (d: Date, year: boolean) =>
			d.toLocaleDateString('de-DE', { day: 'numeric', month: 'long', year: year ? 'numeric' : undefined });
		return `${text(from, false)} bis ${text(to, true)}`;
	});
	const total = $derived(data?.days.reduce((s, d) => s + booked(d), 0) ?? 0);
	const writable = $derived(data?.days.some(canBook) ?? false);
</script>

<svelte:head><title>Kalender – ActaTempus Desktop</title></svelte:head>

<div class="calendar">
	<div class="page__header head">
		<div>
			<h1 class="page__title">Kalender</h1>
			<p class="page__sub">
				{heading}{#if data}, <span class="num">{hours(total)}</span> h gebucht{/if}
			</p>
		</div>
		<div class="page__actions">
			<div class="seg-filter" role="group" aria-label="Ansicht">
				{#each [['day', 'Tag'], ['week', 'Woche']] as const as [how, name] (how)}
					<button
						type="button"
						class={['seg-filter__btn', { 'seg-filter__btn--active': view === how }]}
						aria-pressed={view === how}
						onclick={() => show(day, how)}>{name}</button
					>
				{/each}
			</div>
			<DayNav {day} step={view === 'week' ? 7 : 1} onchange={(d) => show(d)} />
			{#if data?.connected}
				<Button variant="outline" size="icon" aria-label="In ActaTempus öffnen" title="In ActaTempus öffnen" onclick={openActa}>
					<HugeiconsIcon icon={LinkSquare02Icon} strokeWidth={2} />
				</Button>
			{/if}
			<Button disabled={!writable} onclick={add}>
				<HugeiconsIcon icon={PlusSignIcon} strokeWidth={2} />Buchen
			</Button>
		</div>
	</div>

	{#if error}
		<div class="alert alert--danger">{error}</div>
	{:else}
		{#if data && (theClock.state?.expired || !data.connected)}
			<div class="connect"><SignInNotice expired={data.connected} /></div>
		{:else if data?.missing}
			<p class="note">Ohne Verbindung sind nicht die Buchungen aller Tage bekannt.</p>
		{/if}
		<div class="grid" bind:this={scroller} style="--row:{row}px;--days:{shown.length}">
			<div class="corner"></div>
			{#each shown as name (name)}
				{const d = $derived(data?.days.find((x) => x.day === name))}
				<button
					type="button"
					class={['dayhead', { today: name === today() }]}
					title={d ? `${hours(d.activeSeconds)} h am Rechner` : undefined}
					onclick={() => show(name, view === 'day' ? 'week' : 'day')}
				>
					<b>{WEEKDAYS_DE[parseDay(name).getDay()]} {parseDay(name).getDate()}.</b>
					<span class="num">{d && booked(d) ? `${hours(booked(d))} h` : ''}</span>
				</button>
			{/each}

			<div class="axis" aria-hidden="true">
				{#each { length: 23 } as _, i (i)}<span style="top:{(i + 1) * row}px">{i + 1}:00</span>{/each}
			</div>
			{#each shown as name (name)}
				{const d = $derived(data?.days.find((x) => x.day === name))}
				<div class={['col', { wide: view === 'day' }]}>
					{#if d}
						<div class="computer">
							{#each d.timeline as s, i (i)}
								{const b = $derived(box(s, d))}
								<div
									class="stretch"
									style="top:{b.top}px;height:max(1px,{b.height}px);--color:{programs.color(s.program)}"
									title="{s.program}, {clock(s.start)}–{endClock(s.end, d.end)}"
								>
									{#if view === 'day' && b.height >= 15}{s.program}{/if}
								</div>
							{/each}
						</div>
						<div
							class={['lane', { free: canBook(d) }]}
							role="presentation"
							onpointerdown={(e) => down(e, d)}
							onpointermove={move}
							onpointerup={() => up(d)}
							onpointercancel={() => (drawn = null)}
						>
							{#each lanes(on(d)) as { item: entry, lane, of } (entry.id)}
								{const b = $derived(box(entry, d))}
								<button
									type="button"
									class={['booking', { timer: entry.timer, waits: entry.waiting, problem: entry.problem }]}
									style="top:{b.top}px;height:max(5px,{b.height - 1}px);left:{(lane / of) * 100}%;width:{100 / of}%"
									title="{clock(entry.start)}–{endClock(entry.end, d.end)} {entry.project}"
									aria-label="{entry.project}, {clock(entry.start)} bis {endClock(entry.end, d.end)}"
									onclick={() => open(entry, d)}
								>
									{#if b.height >= 16}
										<b>{entry.project}</b>
										{#if b.height >= 34}
											<small class="num">{clock(entry.start)}–{entry.timer ? 'jetzt' : endClock(entry.end, d.end)}</small>
										{/if}
										{#if b.height >= 52}
											<small>{[entry.activity, entry.description].filter(Boolean).join(' · ')}</small>
										{/if}
									{/if}
								</button>
							{/each}
							{#if drawn?.day === d.day && Math.abs(drawn.to - drawn.from) >= 0.2}
								{const from = $derived(momentOf(Math.min(drawn.from, drawn.to), d.day))}
								{const to = $derived(momentOf(Math.max(drawn.from, drawn.to), d.day))}
								{const b = $derived(box({ start: from, end: to }, d))}
								<div class="drawing num" style="top:{b.top}px;height:{b.height}px">
									{clock(from)}–{endClock(to, d.end)}
								</div>
							{/if}
						</div>
						{#if name === today()}
							<div class="now" style="top:{hourOf(theClock.now, d) * row}px"></div>
						{/if}
					{/if}
				</div>
			{/each}
		</div>
	{/if}
</div>

<EntryDialog bind:draft onsaved={load} />
<EntryInfo bind:entry={looking} onundone={load} />

<style>
	.calendar {
		display: flex;
		flex-direction: column;
		height: 100%;
	}
	.head {
		flex-shrink: 0;
		margin-bottom: var(--s-4);
	}
	.note {
		margin: 0 0 var(--s-3);
		font-size: 13px;
		color: var(--slate);
	}
	.connect {
		margin-bottom: var(--s-3);
	}
	.grid {
		flex: 1;
		min-height: 0;
		display: grid;
		grid-template-columns: 52px repeat(var(--days), minmax(0, 1fr));
		grid-template-rows: auto calc(24 * var(--row));
		overflow-y: auto;
		border: 1px solid var(--line);
		border-radius: var(--r-3);
		background: var(--white);
	}
	.corner,
	.dayhead {
		position: sticky;
		top: 0;
		z-index: 3;
		height: 40px;
		border: 0;
		border-bottom: 1px solid var(--line);
		background: var(--white);
	}
	.dayhead {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 6px;
		padding: 0 10px;
		border-left: 1px solid var(--line);
		font-size: 13px;
	}
	.dayhead span {
		font-size: 12px;
		color: var(--slate);
	}
	.dayhead:hover {
		background: var(--paper);
	}
	.today b {
		color: var(--gold);
	}
	.axis {
		position: relative;
	}
	.axis span {
		position: absolute;
		right: 8px;
		transform: translateY(-50%);
		font-family: var(--font-mono);
		font-size: 11px;
		color: var(--slate);
	}
	.col {
		position: relative;
		display: grid;
		grid-template-columns: 10px minmax(0, 1fr);
		border-left: 1px solid var(--line);
		background: repeating-linear-gradient(
			to bottom,
			transparent 0 calc(var(--row) - 1px),
			var(--line) calc(var(--row) - 1px) var(--row)
		);
	}
	.col.wide {
		grid-template-columns: 34% minmax(0, 1fr);
	}
	.computer,
	.lane {
		position: relative;
	}
	.computer {
		background: color-mix(in srgb, var(--paper-2) 60%, transparent);
	}
	.stretch {
		position: absolute;
		inset-inline: 0;
		overflow: hidden;
		background: var(--color);
	}
	.wide .stretch {
		padding-left: 14px;
		background: linear-gradient(to right, var(--color) 6px, color-mix(in srgb, var(--color) 14%, var(--white)) 6px);
		font-size: 11px;
		line-height: 15px;
		white-space: nowrap;
		color: var(--ink);
	}
	.lane {
		margin-inline: 3px 4px;
		touch-action: pan-y;
	}
	.lane.free {
		cursor: cell;
	}
	.booking {
		position: absolute;
		display: flex;
		flex-direction: column;
		justify-content: flex-start;
		padding: 1px 6px;
		overflow: hidden;
		border: 0;
		border-left: 3px solid var(--wine);
		border-radius: 3px;
		background: var(--wine-tint);
		box-shadow: 0 0 0 1px var(--white);
		color: var(--ink);
		font-size: 12px;
		line-height: 1.35;
		text-align: left;
		cursor: pointer;
	}
	.booking:hover {
		background: color-mix(in srgb, var(--wine) 20%, var(--white));
	}
	.booking:focus-visible {
		z-index: 1;
		outline: 2px solid var(--wine);
	}
	.booking b,
	.booking small {
		flex-shrink: 0;
		max-width: 100%;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.booking small {
		font-size: 11px;
		color: var(--slate);
	}
	.booking.timer {
		border-left-color: var(--gold);
		background: var(--gold-soft);
	}
	.booking.waits {
		outline: 1px dashed var(--wine);
		outline-offset: -1px;
		background: var(--white);
	}
	.booking.problem {
		border-left-color: var(--danger);
		outline: 1px solid var(--danger);
		outline-offset: -1px;
		background: var(--white);
	}
	.drawing {
		position: absolute;
		inset-inline: 0;
		padding: 2px 6px;
		border-radius: 3px;
		background: var(--wine);
		color: var(--white);
		font-size: 11px;
		pointer-events: none;
	}
	.now {
		position: absolute;
		inset-inline: 0;
		z-index: 2;
		height: 2px;
		background: var(--gold);
		pointer-events: none;
	}
</style>
