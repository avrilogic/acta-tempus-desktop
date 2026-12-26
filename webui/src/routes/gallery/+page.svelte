<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import {
		ArrowLeft01Icon,
		ArrowRight01Icon,
		Calendar03Icon,
		ImageAdd02Icon,
		PauseIcon,
		PlayIcon
	} from '@hugeicons/core-free-icons';
	import { toast } from 'svelte-sonner';
	import { api, message, type DayCount, type Pin, type Shot } from '#lib/api.js';
	import MonthGrid from '#lib/components/MonthGrid.svelte';
	import ProgramIcon from '#lib/components/ProgramIcon.svelte';
	import ProgramLegend from '#lib/components/ProgramLegend.svelte';
	import ScrubBar from '#lib/components/ScrubBar.svelte';
	import ZoomImage from '#lib/components/ZoomImage.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Pictures } from '#lib/pictures.js';
	import { programs } from '#lib/programs.svelte.js';
	import { nearest, programsOf, runs } from '#lib/runs.js';
	import { clockSeconds, count, dayLabel, today } from '#lib/time.js';
	import { localDateKey } from '#lib/utils.js';

	/** Somebody reading changes nothing on the screen, so nothing is recorded
	 * for a while. A search leaves out what does not match, so there a gap is
	 * one sooner. */
	const maxGap = { all: 5 * 60_000, search: 30_000 };
	const fastest = 30;

	let q = $state('');
	let days = $state.raw<DayCount[]>([]);
	let day = $state(today());
	let shots = $state.raw<Shot[]>([]);
	let pins = $state.raw<Pin[]>([]);
	let index = $state(0);
	let playing = $state(false);
	let speed = $state(Math.min(fastest, Math.max(1, Number(localStorage.getItem('gallery:speed')) || 4)));
	let calendar = $state(localStorage.getItem('gallery:calendar') !== 'closed');
	let focus = $state('');
	let loading = $state(true);
	let error = $state('');
	let picture = $state.raw<HTMLImageElement | null>(null);
	let viewer = $state<ReturnType<typeof ZoomImage>>();

	const shot = $derived(shots[index]);
	const program = $derived(shot ? programs.name(shot.process) : '');
	const stretches = $derived(runs(shots, (p) => programs.name(p), q ? maxGap.search : maxGap.all));
	const names = $derived(programsOf(stretches));
	const kept = $derived(pins.filter((p) => p.shotId === shot?.id));
	const [before, after] = $derived([days.findLast((d) => d.day < day), days.find((d) => d.day > day)]);

	const pictures = new Pictures();
	let asked = 0;

	/** Days for the search, then the pictures of one of them, the last or the
	 * one closest to a moment. */
	async function search(wanted = day, at = Infinity) {
		const mine = ++asked;
		playing = false;
		try {
			const found = await api.days(q);
			const next = found.some((d) => d.day === wanted) ? wanted : (found.at(-1)?.day ?? wanted);
			const [list, marked] = found.length
				? await Promise.all([api.shots(next, q), api.pins(next)])
				: [[], []];
			if (mine !== asked) return; // a newer search is on its way
			[days, day, shots, pins, error] = [found, next, list, marked, ''];
			index = nearest(list, at);
		} catch (e) {
			if (mine === asked) error = message(e);
		}
		if (mine === asked) loading = false;
	}

	let typing: ReturnType<typeof setTimeout>;
	function typed() {
		clearTimeout(typing);
		typing = setTimeout(() => search(), 250);
	}

	onMount(() => {
		// "Bilder ansehen" at a block of the day leads to its start.
		const at = Number(page.url.searchParams.get('at'));
		if (at) search(localDateKey(new Date(at)), at);
		else search();
		return () => {
			playing = false;
			clearTimeout(typing);
		};
	});

	/** Loads one picture after the other and always the one wanted now, so a
	 * quick drag over a thousand of them stays quick. */
	let showing = false;
	async function show() {
		if (showing) return;
		showing = true;
		for (let id = 0; shot && shot.id !== id; ) {
			id = shot.id;
			picture = await pictures.get(id).catch(() => null);
		}
		if (!shot) picture = null;
		showing = false;
	}
	$effect(() => {
		void shot?.id;
		untrack(show);
	});

	const go = (n: number) => (index = Math.min(shots.length - 1, Math.max(0, index + n)));
	const wait = (ms: number) => new Promise((done) => setTimeout(done, ms));

	/** The next picture comes when it is there, so a slow disk plays slower
	 * instead of skipping. */
	let turn = 0;
	async function play() {
		const mine = ++turn;
		playing = true;
		if (index >= shots.length - 1) index = 0;
		while (playing && mine === turn && index < shots.length - 1) {
			const at = index;
			const due = performance.now() + 1000 / speed;
			const ahead = shots.slice(at + 1, at + 6).map((s) => pictures.get(s.id).catch(() => null));
			await ahead[0];
			await wait(due - performance.now());
			if (playing && mine === turn && index === at) index = at + 1;
		}
		if (mine === turn) playing = false;
	}

	function togglePlay() {
		if (playing) playing = false;
		else play();
	}

	function toggleCalendar() {
		calendar = !calendar;
		localStorage.setItem('gallery:calendar', calendar ? 'open' : 'closed');
	}

	/** Keeps what shows for the booking of this time, or lets go of it. */
	async function keep() {
		const cut = viewer?.cut() ?? null;
		const undo = !cut && kept.some((p) => !p.entryId);
		try {
			if (undo) await Promise.all(kept.filter((p) => !p.entryId).map((p) => api.unpin(p.id)));
			else await api.pin(shot.id, cut);
			const of = day;
			const fresh = await api.pins(of);
			if (of === day) pins = fresh;
		} catch (e) {
			toast.error(message(e));
			return;
		}
		if (undo) return;
		toast.success(cut ? 'Ausschnitt gemerkt' : 'Bild gemerkt', {
			description: 'Es geht mit, wenn du diese Zeit buchst.',
			action: { label: 'Zum Tag', onClick: () => goto(`/?day=${day}`) }
		});
	}

	function keys(e: KeyboardEvent) {
		const target = e.target as HTMLElement;
		if (!shot || e.ctrlKey || e.altKey || target.closest('input')) return;
		if (e.key === ' ' && target.closest('button, a')) return;
		const step = e.shiftKey ? 10 : 1;
		if (e.key === 'ArrowLeft') go(-step);
		else if (e.key === 'ArrowRight') go(step);
		else if (e.key === 'Home') go(-Infinity);
		else if (e.key === 'End') go(Infinity);
		else if (e.key === ' ') togglePlay();
		else if (e.key === '+') viewer?.zoomBy(1.5);
		else if (e.key === '-') viewer?.zoomBy(1 / 1.5);
		else if (e.key === '0') viewer?.reset();
		else if (e.key === 'm') keep();
		else return;
		e.preventDefault();
	}
</script>

<svelte:head><title>Galerie – ActaTempus Desktop</title></svelte:head>
<svelte:window onkeydown={keys} />

<div class="gallery">
	<header>
		<h1 class="page__title">Galerie</h1>
		<div class="day">
			<Button
				variant="outline"
				size="icon-sm"
				aria-label="Vorheriger Tag mit Bildern"
				disabled={!before}
				onclick={() => before && search(before.day)}
			>
				<HugeiconsIcon icon={ArrowLeft01Icon} strokeWidth={2} />
			</Button>
			<Button
				variant="outline"
				size="icon-sm"
				aria-label="Nächster Tag mit Bildern"
				disabled={!after}
				onclick={() => after && search(after.day)}
			>
				<HugeiconsIcon icon={ArrowRight01Icon} strokeWidth={2} />
			</Button>
			<span>{dayLabel(day)}{shots.length ? `, ${count(shots.length)} Bilder` : ''}</span>
		</div>
		<Input
			type="search"
			class="ml-auto w-[300px]"
			placeholder="Fenstertitel oder Programm suchen"
			aria-label="Suchen"
			bind:value={q}
			oninput={typed}
		/>
		<Button variant="outline" aria-pressed={calendar} onclick={toggleCalendar}>
			<HugeiconsIcon icon={Calendar03Icon} strokeWidth={2} />Kalender
		</Button>
	</header>

	{#if error}<div class="alert alert--danger">{error}</div>{/if}

	<div class="body">
		<section class="viewer">
			{#if shot}
				<ZoomImage bind:this={viewer} {picture} label="Bildschirm um {clockSeconds(shot.at)}" />
				<ScrubBar
					{shots}
					runs={stretches}
					{index}
					{day}
					{focus}
					marks={pins.map((p) => p.at)}
					onseek={(i) => {
						playing = false;
						index = i;
					}}
				/>
				<div class="bar">
					<Button variant="outline" size="icon-sm" aria-label="Bild zurück" disabled={index === 0} onclick={() => go(-1)}>
						<HugeiconsIcon icon={ArrowLeft01Icon} strokeWidth={2} />
					</Button>
					<Button size="icon-sm" aria-label={playing ? 'Anhalten' : 'Abspielen'} onclick={togglePlay}>
						<HugeiconsIcon icon={playing ? PauseIcon : PlayIcon} strokeWidth={2} />
					</Button>
					<Button
						variant="outline"
						size="icon-sm"
						aria-label="Bild vor"
						disabled={index === shots.length - 1}
						onclick={() => go(1)}
					>
						<HugeiconsIcon icon={ArrowRight01Icon} strokeWidth={2} />
					</Button>
					<label class="speed">
						<input
							type="range"
							min="1"
							max={fastest}
							aria-label="Bilder pro Sekunde"
							bind:value={speed}
							onchange={() => localStorage.setItem('gallery:speed', String(speed))}
						/>
						<span><b class="num">{speed}</b> Bilder/s</span>
					</label>
					<strong class="num">{clockSeconds(shot.at)}</strong>
					<ProgramIcon name={program} size={20} />
					<span class="title" title={shot.title}><b>{program}</b> {shot.title}</span>
					<Button
						variant="outline"
						size="sm"
						aria-pressed={kept.length > 0}
						title="Mit der Buchung dieser Zeit nach ActaTempus geben (M). Vergrößert geht nur der Ausschnitt mit."
						onclick={keep}
					>
						<HugeiconsIcon icon={ImageAdd02Icon} strokeWidth={2} />
						{kept.length ? 'Gemerkt' : 'Für Buchung merken'}
					</Button>
				</div>
				<ProgramLegend {names} bind:focus />
			{:else if !loading}
				<div class="card empty">{q ? 'Dazu gibt es kein Bild.' : 'Es gibt noch keine Bilder.'}</div>
			{/if}
		</section>

		{#if calendar}
			<aside class="card"><MonthGrid {days} {day} onpick={(d) => search(d)} /></aside>
		{/if}
	</div>
</div>

<style>
	.gallery {
		display: flex;
		flex-direction: column;
		gap: var(--s-3);
		height: 100%;
	}
	header,
	.day,
	.bar {
		display: flex;
		align-items: center;
		gap: var(--s-2);
	}
	header {
		gap: var(--s-4);
	}
	header .page__title {
		font-size: 22px;
	}
	.day {
		min-width: 0;
		font-size: 13px;
		color: var(--slate);
		white-space: nowrap;
	}
	.body {
		display: flex;
		flex: 1;
		gap: var(--s-4);
		min-height: 0;
	}
	.viewer {
		display: grid;
		/* The picture takes what the rest leaves. */
		grid-template-rows: minmax(0, 1fr);
		grid-auto-rows: auto;
		flex: 1;
		gap: var(--s-3);
		min-width: 0;
	}
	aside {
		flex: 0 0 264px;
		align-self: flex-start;
	}
	.bar {
		min-width: 0;
		font-size: 13px;
	}
	.speed {
		display: flex;
		align-items: center;
		gap: var(--s-2);
		margin: 0 var(--s-3);
		font-size: 12px;
		color: var(--slate);
		white-space: nowrap;
	}
	.speed input {
		width: 130px;
		accent-color: var(--wine);
	}
	.speed .num {
		display: inline-block;
		width: 2ch;
		text-align: right;
		color: var(--ink);
	}
	.title {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		color: var(--slate);
	}
	.title b {
		color: var(--ink);
	}
</style>
