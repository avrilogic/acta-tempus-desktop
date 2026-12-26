<!-- What ActaTempus did not take: only the person can say what becomes of it. -->
<script lang="ts">
	import { api, type Waiting } from '#lib/api.js';
	import type { Draft } from '#lib/components/EntryDialog.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { theClock } from '#lib/clock.svelte.js';
	import { addDays, clock, endClock, parseDay, today } from '#lib/time.js';
	import { localDateKey } from '#lib/utils.js';

	let { onedit }: { onedit: (draft: Draft) => void } = $props();

	const dayOf = (op: Waiting) => localDateKey(new Date(op.start));
	const dayEnd = (op: Waiting) => parseDay(addDays(dayOf(op), 1)).getTime();

	function what(op: Waiting): string {
		const from = clock(op.start);
		switch (op.kind) {
			case 'entry':
				return `${op.project}, ${from}–${endClock(op.end, dayEnd(op))}`;
			case 'start':
				return `Uhr für ${op.project} ab ${from}`;
			case 'stop':
				return `${op.project}, Uhr angehalten um ${clock(op.end)}`;
			case 'text':
				return `Beschreibung für ${op.project || 'die laufende Uhr'}`;
			case 'clock_in':
				return `Einstempeln um ${from}`;
			case 'clock_out':
				return `Ausstempeln um ${from}`;
		}
	}
	const when = (op: Waiting) =>
		dayOf(op) === today() ? 'Heute' : new Date(op.start).toLocaleDateString('de-DE');
</script>

{#if theClock.problems.length}
	<section>
		<div class="section-head"><h2 class="section-head__title">Braucht dich</h2></div>
		<div class="entries">
			{#each theClock.problems as op (op.id)}
				<div class="entry waiting">
					<div class="entry__time">{when(op)}</div>
					<div class="entry__info">
						<p class="h">{what(op)}</p>
						<p class="s why">{op.problem}</p>
					</div>
					<div class="entry__actions">
						{#if op.kind === 'entry'}
							<Button
								size="sm"
								onclick={() =>
									onedit({
										day: dayOf(op),
										start: op.start,
										end: op.end,
										dayEnd: dayEnd(op),
										task: op,
										waiting: op.id,
										problem: op.problem
									})}>Ändern</Button
							>
						{/if}
						<Button
							variant="outline"
							size="sm"
							disabled={theClock.busy}
							onclick={() => theClock.run(() => api.retry(op.id))}>Noch einmal</Button
						>
						<Button
							variant="outline"
							size="sm"
							disabled={theClock.busy}
							onclick={() => theClock.run(() => api.discard(op.id))}>Verwerfen</Button
						>
					</div>
				</div>
			{/each}
		</div>
	</section>
{/if}

<style>
	.waiting {
		grid-template-columns: 100px 1fr auto;
		padding: var(--s-3) var(--s-5);
	}
	.why {
		color: var(--danger);
	}
	.waiting .entry__actions {
		gap: var(--s-2);
	}
</style>
