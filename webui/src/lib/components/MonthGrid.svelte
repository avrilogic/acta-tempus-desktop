<!-- A month; days with recordings can be chosen, darker means more of them. -->
<script lang="ts">
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import { ArrowLeft01Icon, ArrowRight01Icon } from '@hugeicons/core-free-icons';
	import type { DayCount } from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { addDays, count, parseDay } from '#lib/time.js';
	import { localDateKey, MONTHS_DE } from '#lib/utils.js';

	let { days, day, onpick }: { days: DayCount[]; day: string; onpick: (day: string) => void } =
		$props();

	/** Set by the arrows; follows the chosen day until then. */
	let turned = $state<{ from: string; month: string } | null>(null);
	const month = $derived(turned?.from === day ? turned.month : day.slice(0, 7));
	const counts = $derived(new Map(days.map((d) => [d.day, d.count])));
	const most = $derived(Math.max(1, ...days.map((d) => d.count)));

	const cells = $derived.by(() => {
		const first = parseDay(`${month}-01`);
		const start = addDays(`${month}-01`, -((first.getDay() + 6) % 7));
		return Array.from({ length: 42 }, (_, i) => {
			const cell = addDays(start, i);
			return { cell, n: counts.get(cell) ?? 0 };
		});
	});

	function turn(n: number) {
		const d = parseDay(`${month}-01`);
		d.setMonth(d.getMonth() + n);
		turned = { from: day, month: localDateKey(d).slice(0, 7) };
	}
</script>

<div class="month">
	<div class="month__hd">
		<Button variant="outline" size="icon-xs" aria-label="Monat zurück" onclick={() => turn(-1)}>
			<HugeiconsIcon icon={ArrowLeft01Icon} strokeWidth={2} />
		</Button>
		<strong>{MONTHS_DE[Number(month.slice(5)) - 1]} {month.slice(0, 4)}</strong>
		<Button variant="outline" size="icon-xs" aria-label="Monat vor" onclick={() => turn(1)}>
			<HugeiconsIcon icon={ArrowRight01Icon} strokeWidth={2} />
		</Button>
	</div>
	<div class="month__grid">
		{#each ['Mo', 'Di', 'Mi', 'Do', 'Fr', 'Sa', 'So'] as name (name)}<span>{name}</span>{/each}
		{#each cells as { cell, n } (cell)}
			<button
				type="button"
				disabled={!n}
				class={{ out: !cell.startsWith(month), chosen: cell === day }}
				style={n ? `--fill:${Math.round(12 + (n / most) * 40)}%` : undefined}
				title={n ? `${count(n)} Bilder` : undefined}
				aria-pressed={cell === day}
				onclick={() => onpick(cell)}>{Number(cell.slice(8))}</button
			>
		{/each}
	</div>
</div>

<style>
	.month__hd {
		display: flex;
		align-items: center;
		justify-content: space-between;
		margin-bottom: var(--s-3);
		font-size: 14px;
	}
	.month__grid {
		display: grid;
		grid-template-columns: repeat(7, 1fr);
		gap: 2px;
		font-size: 12px;
		text-align: center;
	}
	.month__grid span {
		padding: 4px 0;
		font-size: 11px;
		font-weight: 600;
		color: var(--slate);
	}
	.month__grid button {
		aspect-ratio: 1;
		border: none;
		border-radius: var(--r-2);
		background: transparent;
		color: var(--mute);
	}
	.month__grid button:not(:disabled) {
		background: color-mix(in srgb, var(--wine) var(--fill), white);
		color: var(--ink);
		font-weight: 600;
	}
	.month__grid button:disabled {
		cursor: default;
	}
	.month__grid button.chosen {
		background: var(--wine) !important;
		color: var(--white) !important;
	}
	.month__grid .out {
		opacity: 0.4;
	}
</style>
