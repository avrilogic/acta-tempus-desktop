<!-- Hours per day as columns, one hue, with a value on hover or focus. -->
<script lang="ts">
	import type { Sum } from '#lib/api.js';
	import { addDays, dayLabel, hours, parseDay } from '#lib/time.js';
	import { WEEKDAYS_DE } from '#lib/utils.js';

	let { days, from, to }: { days: Sum[]; from: string; to: string } = $props();

	const all = $derived.by(() => {
		const known = new Map(days.map((d) => [d.name, d.seconds]));
		const out: Sum[] = [];
		for (let d = from; d <= to; d = addDays(d, 1)) out.push({ name: d, seconds: known.get(d) ?? 0 });
		return out;
	});
	/** Full hours on the axis, in steps that give two to five lines. */
	const axis = $derived.by(() => {
		const most = Math.max(1, ...all.map((d) => d.seconds / 3600));
		const step = [1, 2, 4, 6].find((s) => most / s <= 5) ?? 6;
		const top = Math.ceil(most / step) * step;
		return { top, lines: Array.from({ length: top / step + 1 }, (_, i) => i * step) };
	});
	const every = $derived(Math.ceil(all.length / 16));
	const label = (day: string) =>
		all.length <= 7
			? WEEKDAYS_DE[parseDay(day).getDay()]
			: `${Number(day.slice(8))}.${Number(day.slice(5, 7))}.`;
	let hovered = $state<number | null>(null);
</script>

<div class="chart">
	<div class="plot">
		{#each axis.lines as h (h)}
			<div class="grid-line" style="bottom:{(h / axis.top) * 100}%"><span>{h} h</span></div>
		{/each}
		<div class="cols">
			{#each all as d, i (d.name)}
				<button
					type="button"
					class="col"
					aria-label="{dayLabel(d.name)}: {hours(d.seconds)} Stunden"
					onpointerenter={() => (hovered = i)}
					onpointerleave={() => (hovered = null)}
					onfocus={() => (hovered = i)}
					onblur={() => (hovered = null)}
				>
					<span class="bar" style="height:{(d.seconds / 3600 / axis.top) * 100}%"></span>
				</button>
			{/each}
		</div>
		{#if hovered !== null && all[hovered]}
			<div class="tip" style="left:clamp(90px,{((hovered + 0.5) / all.length) * 100}%,calc(100% - 90px))">
				{dayLabel(all[hovered].name)}
				<strong class="num">{hours(all[hovered].seconds)} h</strong>
			</div>
		{/if}
	</div>
	<div class="labels" aria-hidden="true">
		{#each all as d, i (d.name)}<span>{i % every === 0 ? label(d.name) : ''}</span>{/each}
	</div>
</div>

<style>
	.chart {
		padding-left: 34px;
	}
	.plot {
		position: relative;
		height: 180px;
	}
	.grid-line {
		position: absolute;
		left: 0;
		right: 0;
		border-top: 1px solid var(--line);
	}
	.grid-line span {
		position: absolute;
		right: 100%;
		margin-right: 8px;
		transform: translateY(-50%);
		font-size: 11px;
		color: var(--slate);
		white-space: nowrap;
	}
	.cols,
	.labels {
		display: flex;
	}
	.cols {
		position: absolute;
		inset: 0;
	}
	.col {
		flex: 1;
		min-width: 0;
		display: flex;
		align-items: flex-end;
		justify-content: center;
		padding: 0 1px;
		border: none;
		background: none;
		cursor: default;
	}
	.bar {
		width: 100%;
		max-width: 24px;
		border-radius: 4px 4px 0 0;
		background: var(--wine);
	}
	.col:hover .bar,
	.col:focus-visible .bar {
		background: var(--wine-deep);
	}
	.labels {
		margin-top: 6px;
		font-size: 11px;
		color: var(--slate);
	}
	.labels span {
		flex: 1;
		min-width: 0;
		display: flex;
		justify-content: center;
		white-space: nowrap;
	}
	.tip {
		position: absolute;
		bottom: calc(100% + 4px);
		transform: translateX(-50%);
		padding: 6px 10px;
		border: 1px solid var(--line);
		border-radius: var(--r-2);
		background: var(--white);
		box-shadow: var(--shadow-md);
		font-size: 12px;
		white-space: nowrap;
		pointer-events: none;
	}
	.tip strong {
		margin-left: 6px;
	}
</style>
