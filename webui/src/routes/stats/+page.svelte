<script lang="ts">
	import { onMount } from 'svelte';
	import { api, message, type Stats } from '#lib/api.js';
	import BarList from '#lib/components/BarList.svelte';
	import DayColumns from '#lib/components/DayColumns.svelte';
	import { Input } from '#lib/components/ui/input/index.js';
	import { addDays, hours, isDay, today } from '#lib/time.js';

	const presets = [
		{ label: 'Heute', days: 1 },
		{ label: '7 Tage', days: 7 },
		{ label: '30 Tage', days: 30 },
		{ label: '90 Tage', days: 90 }
	];

	let from = $state(addDays(today(), -6));
	let to = $state(today());
	let data = $state<Stats | null>(null);
	let error = $state('');
	let asked = 0;

	const worked = $derived(data?.days.length ?? 0);
	const active = $derived(presets.find((p) => to === today() && from === addDays(today(), 1 - p.days)));

	async function show(a: string, b: string) {
		if (!isDay(a) || !isDay(b)) return;
		[from, to] = [a, b];
		const mine = ++asked;
		try {
			const fresh = await api.stats(a, b);
			if (mine === asked) [data, error] = [fresh, ''];
		} catch (e) {
			if (mine === asked) [data, error] = [null, message(e)];
		}
	}

	onMount(() => {
		show(from, to);
	});
</script>

<svelte:head><title>Statistik – ActaTempus Desktop</title></svelte:head>

<div class="page__header">
	<div>
		<h1 class="page__title">Statistik</h1>
		<p class="page__sub">Zeit am Rechner, ohne Pausen</p>
	</div>
	<div class="page__actions">
		<div class="seg-filter">
			{#each presets as p (p.days)}
				<button
					type="button"
					class={['seg-filter__btn', { 'seg-filter__btn--active': p === active }]}
					aria-pressed={p === active}
					onclick={() => show(addDays(today(), 1 - p.days), today())}>{p.label}</button
				>
			{/each}
		</div>
		<Input
			type="date"
			class="w-[145px]"
			aria-label="Von"
			max={to}
			value={from}
			onchange={(e) => show(e.currentTarget.value, to)}
		/>
		<Input
			type="date"
			class="w-[145px]"
			aria-label="Bis"
			min={from}
			max={today()}
			value={to}
			onchange={(e) => show(from, e.currentTarget.value)}
		/>
	</div>
</div>

{#if error}
	<div class="alert alert--danger">{error}</div>
{:else if data}
	<div class="stack">
		<div class="stat-strip">
			<div class="stat-strip__item">
				<span class="stat-strip__label">Am Rechner</span>
				<span class="stat-strip__value">{hours(data.seconds)}<span class="unit">h</span></span>
			</div>
			<div class="stat-strip__item">
				<span class="stat-strip__label">Tage mit Arbeit</span>
				<span class="stat-strip__value">{worked}</span>
			</div>
			<div class="stat-strip__item">
				<span class="stat-strip__label">Im Schnitt pro Tag</span>
				<span class="stat-strip__value"
					>{hours(worked ? data.seconds / worked : 0)}<span class="unit">h</span></span
				>
			</div>
		</div>

		{#if data.seconds === 0}
			<div class="card empty">In diesem Zeitraum wurde nichts erfasst.</div>
		{:else}
			{#if from !== to}
				<section class="card">
					<h2 class="card__title title">Stunden pro Tag</h2>
					<DayColumns days={data.days} {from} {to} />
				</section>
			{/if}
			<div class="two">
				<section class="card">
					<h2 class="card__title title">Projekte und Ordner</h2>
					{#if data.topics.length}
						<BarList items={data.topics} total={data.seconds} />
					{:else}
						<p class="field-hint">Noch keine Zeit in einem Editor und keine Regel, die passt.</p>
					{/if}
				</section>
				<section class="card">
					<h2 class="card__title title">Programme</h2>
					<BarList items={data.programs} total={data.seconds} ofPrograms />
				</section>
			</div>
		{/if}
	</div>
{/if}

<style>
	.title {
		margin: 0 0 var(--s-5);
	}
	.two {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: var(--s-5);
		align-items: start;
	}
</style>
