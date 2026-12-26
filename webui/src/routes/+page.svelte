<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import { ArrowTurnBackwardIcon, ImageUploadIcon } from '@hugeicons/core-free-icons';
	import { toast } from 'svelte-sonner';
	import { api, message, type Catalog, type Day, type Entry, type Pin } from '#lib/api.js';
	import BlockCard from '#lib/components/BlockCard.svelte';
	import DayNav from '#lib/components/DayNav.svelte';
	import DayTimeline from '#lib/components/DayTimeline.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { isHidden, loadHidden, saveHidden, type Hidden } from '#lib/hidden.js';
	import { upload, waiting } from '#lib/pins.js';
	import { clock, dayLabel, endClock, hours, isDay, today } from '#lib/time.js';

	let day = $state(today());
	let data = $state<Day | null>(null);
	let error = $state('');
	let catalog = $state<Catalog>({ projects: [], activities: [] });
	let pins = $state.raw<Pin[]>([]);
	let hidden = $state<Hidden[]>([]);
	/** The entry that a button works on. */
	let busy = $state('');

	const open = $derived(data?.blocks.filter((b) => !isHidden(b, hidden)) ?? []);
	const hiddenCount = $derived((data?.blocks.length ?? 0) - open.length);
	const sum = (list: { start: number; end: number }[]) =>
		list.reduce((s, x) => s + (x.end - x.start) / 1000, 0);

	async function load(wanted = day) {
		try {
			const [fresh, kept] = await Promise.all([api.day(wanted), api.pins(wanted)]);
			if (wanted !== day) return; // the person moved on
			[data, pins] = [fresh, kept];
			error = '';
		} catch (e) {
			if (wanted === day) error = message(e);
		}
	}

	function show(next: string) {
		day = next;
		data = null;
		hidden = loadHidden(next);
		load();
	}

	onMount(() => {
		const asked = page.url.searchParams.get('day') ?? '';
		show(isDay(asked) ? asked : day);
		api
			.catalog()
			.then((c) => (catalog = c))
			.catch(() => {}); // the day says what is wrong with the connection
		// Today goes on while the page is open.
		const timer = setInterval(() => {
			if (day === today() && document.visibilityState === 'visible') load();
		}, 60_000);
		return () => clearInterval(timer);
	});

	function hide(block: Hidden) {
		hidden = [...hidden, { start: block.start, end: block.end }];
		saveHidden(day, hidden);
	}

	function showAll() {
		hidden = [];
		saveHidden(day, hidden);
	}

	async function undo(entry: Entry) {
		busy = entry.id;
		try {
			await api.unbook(entry.id);
			toast.success('Buchung zurückgenommen');
			await load();
		} catch (e) {
			toast.error(message(e));
		}
		busy = '';
	}

	async function unpin(pin: Pin) {
		await api.unpin(pin.id).catch((e) => toast.error(message(e)));
		await load();
	}

	async function attach(entry: Entry) {
		busy = entry.id;
		await upload(waiting(pins, entry), entry.id);
		await load();
		busy = '';
	}

	const sentTo = (entry: Entry) => pins.filter((p) => p.entryId === entry.id).length;
	const openFor = (entry: Entry) => (entry.timer || !data?.writable ? 0 : waiting(pins, entry).length);
	const pictures = (n: number) => (n === 1 ? '1 Bild' : `${n} Bilder`);
</script>

<svelte:head><title>Mein Tag – ActaTempus DVR</title></svelte:head>

<div class="page__header">
	<div>
		<h1 class="page__title">Mein Tag</h1>
		<p class="page__sub">{dayLabel(day)}</p>
	</div>
	<div class="page__actions"><DayNav {day} onchange={show} /></div>
</div>

{#if error}
	<div class="alert alert--danger">{error}</div>
{:else if data}
	<div class="stack">
		{#if data.actaError}
			<div class="alert alert--danger">
				ActaTempus ist nicht erreichbar: {data.actaError} Buchen geht gerade nicht, deine Zeiten werden
				weiter erfasst.
			</div>
		{:else if !data.connected}
			<div class="alert notice">
				Zum Buchen fehlt noch die Verbindung zu ActaTempus.
				<a href="/settings#acta">Jetzt verbinden</a>
			</div>
		{:else if !data.writable}
			<div class="alert notice">In ActaTempus lässt sich dieser Tag nicht mehr buchen.</div>
		{/if}

		<div class="stat-strip">
			<div class="stat-strip__item">
				<span class="stat-strip__label">Am Rechner</span>
				<span class="stat-strip__value">{hours(data.activeSeconds)}<span class="unit">h</span></span>
			</div>
			<div class="stat-strip__item">
				<span class="stat-strip__label">Gebucht</span>
				<span class="stat-strip__value">{hours(sum(data.entries))}<span class="unit">h</span></span>
			</div>
			<div class="stat-strip__item">
				<span class="stat-strip__label">Noch offen</span>
				<span class="stat-strip__value">{hours(sum(open))}<span class="unit">h</span></span>
			</div>
		</div>

		<div class="card"><DayTimeline day={data} /></div>

		<section>
			<div class="section-head">
				<h2 class="section-head__title">Noch offen</h2>
				{#if hiddenCount}
					<Button variant="link" onclick={showAll}>{hiddenCount} ausgeblendet, wieder zeigen</Button>
				{/if}
			</div>
			<div class="blocks">
				{#each open as block (block.start)}
					<BlockCard
						{block}
						day={data}
						{catalog}
						{pins}
						onbooked={load}
						onhide={() => hide(block)}
						onunpin={unpin}
					/>
				{:else}
					<div class="card empty">
						{data.activeSeconds ? 'Für diesen Tag ist alles erledigt.' : 'An diesem Tag wurde nichts erfasst.'}
					</div>
				{/each}
			</div>
		</section>

		{#if data.entries.length}
			<section>
				<div class="section-head">
					<h2 class="section-head__title">Gebucht</h2>
				</div>
				<div class="entries">
					{#each data.entries as entry (entry.id)}
						<div class="entry booked">
							<div class="entry__time">{clock(entry.start)}–{endClock(entry.end, data.end)}</div>
							<div class="entry__info">
								<p class="h">{entry.project}{entry.timer ? ' (Timer läuft)' : ''}</p>
								<p class="s">
									{[entry.customer, entry.activity, entry.description, sentTo(entry) && pictures(sentTo(entry))]
										.filter(Boolean)
										.join(' · ')}
								</p>
							</div>
							<div class="entry__dur">{hours((entry.end - entry.start) / 1000)}</div>
							<div class="entry__actions">
								{#if openFor(entry)}
									<Button size="sm" disabled={busy === entry.id} onclick={() => attach(entry)}>
										<HugeiconsIcon icon={ImageUploadIcon} strokeWidth={2} />{pictures(openFor(entry))} anhängen
									</Button>
								{/if}
								{#if entry.mine}
									<Button
										variant="outline"
										size="sm"
										disabled={busy === entry.id}
										onclick={() => undo(entry)}
									>
										<HugeiconsIcon icon={ArrowTurnBackwardIcon} strokeWidth={2} />Zurücknehmen
									</Button>
								{/if}
							</div>
						</div>
					{/each}
				</div>
			</section>
		{/if}
	</div>
{/if}

<style>
	.blocks {
		display: flex;
		flex-direction: column;
		gap: var(--s-3);
	}
	.booked {
		grid-template-columns: 100px 1fr auto minmax(130px, auto);
		padding: var(--s-3) var(--s-5);
	}
	.booked .entry__actions {
		gap: var(--s-2);
		justify-content: flex-end;
	}
	.notice {
		border: 1px solid var(--line-strong);
		background: var(--wine-tint);
		color: var(--ink);
	}
	.notice a {
		font-weight: 600;
		color: var(--wine);
	}
</style>
