<!-- The day as two lanes over one clock: at the computer, and booked. -->
<script lang="ts">
	import type { Day } from '#lib/api.js';
	import ProgramLegend from '#lib/components/ProgramLegend.svelte';
	import { programs } from '#lib/programs.svelte.js';
	import { programsOf } from '#lib/runs.js';
	import { clock, endClock } from '#lib/time.js';

	let { day }: { day: Day } = $props();

	const hour = 3_600_000;
	/** From the first to the last thing of the day, on full hours, 4 h or more. */
	const range = $derived.by(() => {
		const all = [...day.timeline, ...day.entries];
		if (!all.length) return { from: day.start + 8 * hour, to: day.start + 18 * hour };
		const first = Math.min(...all.map((s) => s.start));
		const last = Math.max(...all.map((s) => s.end));
		let from = day.start + Math.floor((first - day.start) / hour) * hour;
		const to = Math.min(day.end, Math.max(from + 4 * hour, day.start + Math.ceil((last - day.start) / hour) * hour));
		from = Math.max(day.start, Math.min(from, to - 4 * hour));
		return { from, to };
	});
	const x = (ms: number) => ((ms - range.from) / (range.to - range.from)) * 100;
	const ticks = $derived.by(() => {
		const n = Math.round((range.to - range.from) / hour);
		const step = n > 10 ? 2 : 1;
		return Array.from({ length: Math.floor(n / step) + 1 }, (_, i) => range.from + i * step * hour);
	});

	let focus = $state('');
	const names = $derived(programsOf(day.timeline));

	let tip = $state<{ x: number; title: string; text: string } | null>(null);
	const span = (s: { start: number; end: number }) =>
		`${clock(s.start)}–${endClock(s.end, day.end)}`;

	const lanes = $derived([
		{
			name: 'Am Rechner',
			marks: day.timeline.map((s) => ({
				...s,
				title: s.program,
				color: programs.color(s.program),
				dim: focus !== '' && s.program !== focus,
				waiting: false
			}))
		},
		{
			name: 'Gebucht',
			marks: day.entries.map((e) => ({
				...e,
				title: e.project + (e.timer ? ' (Uhr läuft)' : e.waiting ? ' (noch nicht übertragen)' : ''),
				color: 'var(--teal)',
				dim: false,
				waiting: e.waiting > 0
			}))
		}
	]);
</script>

<div class="timeline">
	{#each lanes as lane (lane.name)}
		<div class="timeline__name">{lane.name}</div>
		<div class="timeline__lane" role="img" aria-label="{lane.name}: {lane.marks.length} Abschnitte">
			{#each lane.marks as m, i (i)}
				<div
					class={['timeline__mark', { dim: m.dim, waits: m.waiting }]}
					style="left:{x(m.start)}%;width:max(2px,{x(m.end) - x(m.start)}%);background:{m.color}"
					role="presentation"
					onpointerenter={() => (tip = { x: x((m.start + m.end) / 2), title: m.title, text: span(m) })}
					onpointerleave={() => (tip = null)}
				></div>
			{/each}
		</div>
	{/each}
	<div></div>
	<div class="timeline__axis" aria-hidden="true">
		{#each ticks as t (t)}
			<span style="left:{x(t)}%">{endClock(t, day.end)}</span>
		{/each}
	</div>
	{#if names.length}
		<div></div>
		<ProgramLegend {names} bind:focus />
	{/if}
	{#if tip}
		<div></div>
		<div class="timeline__tipline">
			<div class="timeline__tip" style="left:clamp(80px,{tip.x}%,calc(100% - 80px))">
				<strong>{tip.title}</strong><span class="num">{tip.text}</span>
			</div>
		</div>
	{/if}
</div>

<style>
	.timeline {
		position: relative;
		display: grid;
		grid-template-columns: 86px 1fr;
		gap: 8px 12px;
		align-items: center;
	}
	.timeline__name {
		font-size: 12px;
		font-weight: 600;
		color: var(--slate);
	}
	.timeline__lane {
		position: relative;
		height: 22px;
		border-radius: var(--r-2);
		background: var(--paper-2);
		overflow: hidden;
	}
	.timeline__mark {
		position: absolute;
		top: 0;
		bottom: 0;
		box-shadow: 1px 0 0 var(--white);
	}
	.dim {
		opacity: 0.15;
	}
	.waits {
		opacity: 0.55;
	}
	.timeline__mark:hover {
		filter: brightness(0.85);
	}
	.timeline__axis {
		position: relative;
		height: 16px;
		margin: 0 14px 0 0;
	}
	.timeline__axis span {
		position: absolute;
		transform: translateX(-50%);
		font-family: var(--font-mono);
		font-size: 11px;
		color: var(--slate);
	}
	.timeline__axis span:first-child {
		transform: none;
	}
	.timeline__tipline {
		position: absolute;
		inset: auto 0 100% 98px;
		pointer-events: none;
	}
	.timeline__tip {
		position: absolute;
		bottom: 6px;
		transform: translateX(-50%);
		display: flex;
		gap: 8px;
		padding: 6px 10px;
		border: 1px solid var(--line);
		border-radius: var(--r-2);
		background: var(--white);
		box-shadow: var(--shadow-md);
		font-size: 12px;
		white-space: nowrap;
	}
</style>
