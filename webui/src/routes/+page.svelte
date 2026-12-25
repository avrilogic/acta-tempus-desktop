<script lang="ts">
	import { onMount } from 'svelte';
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import { ArrowTurnBackwardIcon } from '@hugeicons/core-free-icons';
	import { toast } from 'svelte-sonner';
	import { api, message, type Catalog, type Day, type Entry } from '#lib/api.js';
	import BlockCard from '#lib/components/BlockCard.svelte';
	import DayNav from '#lib/components/DayNav.svelte';
	import DayTimeline from '#lib/components/DayTimeline.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { isHidden, loadHidden, saveHidden, type Hidden } from '#lib/hidden.js';
	import { clock, dayLabel, endClock, hours, today } from '#lib/time.js';

	let day = $state(today());
	let data = $state<Day | null>(null);
	let error = $state('');
	let catalog = $state<Catalog>({ projects: [], activities: [] });
	let hidden = $state<Hidden[]>([]);
	let undoing = $state('');

	const open = $derived(data?.blocks.filter((b) => !isHidden(b, hidden)) ?? []);
	const hiddenCount = $derived((data?.blocks.length ?? 0) - open.length);
	const sum = (list: { start: number; end: number }[]) =>
		list.reduce((s, x) => s + (x.end - x.start) / 1000, 0);

	async function load(wanted = day) {
		try {
			const fresh = await api.day(wanted);
			if (wanted !== day) return; // the person moved on
			data = fresh;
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
		show(day);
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
		undoing = entry.id;
		try {
			await api.unbook(entry.id);
			toast.success('Buchung zurückgenommen');
			await load();
		} catch (e) {
			toast.error(message(e));
		}
		undoing = '';
	}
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
					<BlockCard {block} day={data} {catalog} onbooked={load} onhide={() => hide(block)} />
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
									{[entry.customer, entry.activity, entry.description].filter(Boolean).join(' · ')}
								</p>
							</div>
							<div class="entry__dur">{hours((entry.end - entry.start) / 1000)}</div>
							<div class="entry__actions">
								{#if entry.mine}
									<Button
										variant="outline"
										size="sm"
										disabled={undoing === entry.id}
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
		grid-template-columns: 100px 1fr auto 130px;
		padding: var(--s-3) var(--s-5);
	}
	.booked .entry__actions {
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
