<script lang="ts">
	import { onMount } from 'svelte';
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import {
		ArrowLeft01Icon,
		ArrowRight01Icon,
		PauseIcon,
		PlayIcon,
		ZoomInAreaIcon
	} from '@hugeicons/core-free-icons';
	import { api, message, type DayCount, type Shot } from '#lib/api.js';
	import Choose from '#lib/components/Choose.svelte';
	import MonthGrid from '#lib/components/MonthGrid.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { clockSeconds, count, dayLabel, today } from '#lib/time.js';

	let q = $state('');
	let days = $state<DayCount[]>([]);
	let day = $state(today());
	let shots = $state<Shot[]>([]);
	let index = $state(0);
	let playing = $state(false);
	let speed = $state(4);
	let zoom = $state(false);
	let loading = $state(true);
	let error = $state('');

	const shot = $derived(shots[index]);
	let asked = 0;

	/** Days for the search, then the pictures of one of them. */
	async function search(wanted = day) {
		const mine = ++asked;
		playing = false;
		try {
			const found = await api.days(q);
			const next = found.some((d) => d.day === wanted) ? wanted : (found.at(-1)?.day ?? wanted);
			const list = found.length ? await api.shots(next, q) : [];
			if (mine !== asked) return; // a newer search is on its way
			[days, day, shots, index, error] = [found, next, list, Math.max(0, list.length - 1), ''];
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
		search();
		return () => clearTimeout(typing);
	});

	const go = (n: number) => (index = Math.min(shots.length - 1, Math.max(0, index + n)));

	function togglePlay() {
		if (!playing && index >= shots.length - 1) index = 0;
		playing = !playing;
	}

	/** The next picture comes when this one is there, so a slow disk plays
	 * slower instead of skipping. */
	function shown() {
		if (!playing) return;
		if (index >= shots.length - 1) {
			playing = false;
			return;
		}
		const at = index;
		setTimeout(() => {
			if (playing && index === at) index = at + 1;
		}, 1000 / speed);
	}

	$effect(() => {
		if (playing) shown();
	});

	function keys(e: KeyboardEvent) {
		if ((e.target as HTMLElement).closest('input, button')) return;
		const step = e.shiftKey ? 10 : 1;
		if (e.key === 'ArrowLeft') go(-step);
		else if (e.key === 'ArrowRight') go(step);
		else if (e.key === ' ') togglePlay();
		else return;
		e.preventDefault();
	}
</script>

<svelte:head><title>Galerie – ActaTempus DVR</title></svelte:head>
<svelte:window onkeydown={keys} />

<div class="page__header">
	<div>
		<h1 class="page__title">Galerie</h1>
		<p class="page__sub">
			{dayLabel(day)}{shots.length ? `, ${count(shots.length)} Bilder` : ''}
		</p>
	</div>
	<div class="page__actions">
		<Input
			type="search"
			class="w-[330px]"
			placeholder="Fenstertitel oder Programm suchen"
			aria-label="Suchen"
			bind:value={q}
			oninput={typed}
		/>
	</div>
</div>

{#if error}<div class="alert alert--danger">{error}</div>{/if}

<div class="gallery">
	<section class="card viewer">
		{#if shot}
			<div class={['viewer__image', { zoom }]}>
				<button type="button" aria-label={zoom ? 'Ganz zeigen' : 'Vergrößern'} onclick={() => (zoom = !zoom)}>
					<img src={api.image(shot.id)} alt="Bildschirm um {clockSeconds(shot.at)}" onload={shown} />
				</button>
			</div>
			<input
				type="range"
				class="viewer__scrub"
				aria-label="Zeitpunkt"
				aria-valuetext={clockSeconds(shot.at)}
				min="0"
				max={shots.length - 1}
				bind:value={index}
				oninput={() => (playing = false)}
			/>
			<div class="viewer__bar">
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
				<Choose
					class="w-[110px] flex-none"
					size="sm"
					aria-label="Tempo"
					options={[2, 4, 8, 16].map((n) => [String(n), `${n} Bilder/s`] as const)}
					bind:value={() => String(speed), (v) => (speed = Number(v))}
				/>
				<strong class="num">{clockSeconds(shot.at)}</strong>
				<span class="viewer__title" title={shot.title}><b>{shot.process}</b> {shot.title}</span>
				<Button
					variant="outline"
					size="icon-sm"
					aria-label="Vergrößern"
					aria-pressed={zoom}
					onclick={() => (zoom = !zoom)}
				>
					<HugeiconsIcon icon={ZoomInAreaIcon} strokeWidth={2} />
				</Button>
			</div>
		{:else if !loading}
			<div class="empty">{q ? 'Dazu gibt es kein Bild.' : 'Es gibt noch keine Bilder.'}</div>
		{/if}
	</section>

	<aside class="card"><MonthGrid {days} {day} onpick={(d) => search(d)} /></aside>
</div>

<style>
	.gallery {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 260px;
		gap: var(--s-4);
		align-items: start;
	}
	.viewer {
		padding: var(--s-3);
	}
	.viewer__image {
		display: flex;
		height: calc(100vh - 280px);
		min-height: 280px;
		border-radius: var(--r-2);
		background: var(--paper-2);
		overflow: auto;
	}
	.viewer__image button {
		margin: auto;
		padding: 0;
		border: none;
		background: none;
		cursor: zoom-in;
	}
	.viewer__image:not(.zoom) button {
		width: 100%;
		height: 100%;
	}
	.viewer__image img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: contain;
	}
	.viewer__image.zoom button {
		cursor: zoom-out;
	}
	.viewer__image.zoom img {
		width: auto;
		max-width: none;
		height: auto;
	}
	.viewer__scrub {
		display: block;
		width: 100%;
		margin: var(--s-3) 0;
		accent-color: var(--wine);
	}
	.viewer__bar {
		display: flex;
		align-items: center;
		gap: var(--s-2);
		font-size: 13px;
	}
	.viewer__title {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		color: var(--slate);
	}
	@media (max-width: 1050px) {
		.gallery {
			grid-template-columns: minmax(0, 1fr) 220px;
		}
	}
</style>
