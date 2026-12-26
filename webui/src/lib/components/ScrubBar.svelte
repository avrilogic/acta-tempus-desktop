<!-- The day of the pictures on one clock, colored by the program in front.
     Click or drag to a moment. -->
<script lang="ts">
	import type { Shot } from '#lib/api.js';
	import ProgramIcon from '#lib/components/ProgramIcon.svelte';
	import { programs } from '#lib/programs.svelte.js';
	import { nearest, ticks, type Run } from '#lib/runs.js';
	import { clock, clockSeconds, parseDay } from '#lib/time.js';

	let {
		shots,
		runs,
		index,
		day,
		marks,
		focus,
		onseek
	}: {
		shots: Shot[];
		runs: Run[];
		index: number;
		day: string;
		/** Moments of the pictures that are kept for a booking. */
		marks: number[];
		/** Only this program stands out; '' for all. */
		focus: string;
		onseek: (index: number) => void;
	} = $props();

	const height = 30;
	let width = $state(0);
	let hover = $state<number | null>(null);
	let dragging = $state(false);

	const from = $derived(shots[0].at);
	const to = $derived(Math.max(from + 60_000, runs.at(-1)?.end ?? 0));
	const x = (ms: number) => ((ms - from) / (to - from)) * width;

	/** One path per color: a day has hundreds of stretches. */
	const paths = $derived.by(() => {
		const out = new Map<string, { program: string; d: string }>();
		for (const r of runs) {
			const key = programs.colored(r.program) || r.program === focus ? r.program : '';
			const left = x(r.start);
			let w = Math.max(1.5, x(r.end) - left);
			if (w > 6) w -= 1; // air between neighbours
			const path = out.get(key) ?? { program: key, d: '' };
			path.d += `M${left.toFixed(1)} 0h${w.toFixed(1)}v${height}h-${w.toFixed(1)}z`;
			out.set(key, path);
		}
		return [...out.values()];
	});

	const near = $derived(hover === null ? null : shots[nearest(shots, from + (hover / width) * (to - from))]);

	function at(e: PointerEvent & { currentTarget: HTMLElement }) {
		const left = e.currentTarget.getBoundingClientRect().left;
		return Math.min(width, Math.max(0, e.clientX - left));
	}
	function seek(px: number) {
		const next = nearest(shots, from + (px / width) * (to - from));
		if (next !== index) onseek(next);
	}
</script>

<div class="scrub">
	<div
		class="scrub__bar"
		role="slider"
		tabindex="0"
		aria-label="Zeitpunkt"
		aria-valuemin={0}
		aria-valuemax={shots.length - 1}
		aria-valuenow={index}
		aria-valuetext="{clockSeconds(shots[index].at)}, {programs.name(shots[index].process)}"
		bind:clientWidth={width}
		onpointerdown={(e) => {
			e.currentTarget.setPointerCapture(e.pointerId);
			dragging = true;
			seek(at(e));
		}}
		onpointermove={(e) => {
			hover = at(e);
			if (dragging) seek(hover);
		}}
		onpointerup={() => (dragging = false)}
		onpointercancel={() => (dragging = false)}
		onpointerleave={() => (hover = null)}
	>
		<svg {width} {height} aria-hidden="true">
			{#each paths as p (p.program)}
				<path d={p.d} fill={programs.color(p.program)} opacity={focus && p.program !== focus ? 0.15 : 1} />
			{/each}
		</svg>
		{#each marks as ms, i (i)}<i class="scrub__mark" style="left:{x(ms)}px"></i>{/each}
		<i class="scrub__head" style="left:{x(shots[index].at)}px"></i>
	</div>
	<div class="scrub__axis" aria-hidden="true">
		{#each ticks(from, to, width / 80, parseDay(day).getTime()) as t (t)}
			<span class="num" style="left:clamp(17px,{x(t)}px,calc(100% - 17px))">{clock(t)}</span>
		{/each}
	</div>
	{#if near && hover !== null}
		<div class="scrub__tip" style={hover < width / 2 ? `left:${hover}px` : `right:${width - hover}px`}>
			<span class="num">{clockSeconds(near.at)}</span>
			<ProgramIcon name={programs.name(near.process)} size={16} />
			<strong>{programs.name(near.process)}</strong>
			<span class="truncate">{near.title}</span>
		</div>
	{/if}
</div>

<style>
	.scrub {
		position: relative;
	}
	.scrub__bar {
		position: relative;
		height: 30px;
		border-radius: var(--r-2);
		background: var(--paper-2);
		cursor: pointer;
		touch-action: none;
	}
	.scrub__bar:focus-visible {
		outline: 2px solid var(--wine);
		outline-offset: 2px;
	}
	svg {
		display: block;
		border-radius: var(--r-2);
	}
	.scrub__head {
		position: absolute;
		top: -4px;
		bottom: -4px;
		width: 4px;
		margin-left: -2px;
		border-radius: 2px;
		background: var(--ink);
		box-shadow: 0 0 0 2px var(--white);
		pointer-events: none;
	}
	.scrub__mark {
		position: absolute;
		top: -7px;
		width: 10px;
		height: 10px;
		margin-left: -5px;
		border-radius: 50% 50% 50% 0;
		transform: rotate(-45deg);
		background: var(--gold);
		box-shadow: 0 0 0 2px var(--white);
		pointer-events: none;
	}
	.scrub__axis {
		position: relative;
		height: 18px;
		overflow: hidden;
	}
	.scrub__axis span {
		position: absolute;
		top: 4px;
		transform: translateX(-50%);
		font-size: 11px;
		line-height: 1;
		color: var(--slate);
	}
	.scrub__tip {
		position: absolute;
		bottom: calc(100% + 8px);
		z-index: 5;
		display: flex;
		align-items: center;
		gap: 8px;
		max-width: 520px;
		padding: 6px 10px;
		border: 1px solid var(--line);
		border-radius: var(--r-2);
		background: var(--white);
		box-shadow: var(--shadow-md);
		font-size: 12px;
		white-space: nowrap;
		pointer-events: none;
	}
</style>
