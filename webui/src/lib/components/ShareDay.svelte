<!-- Whether agents may read the day from this computer, and who did last. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type Share } from '#lib/api.js';
	import AskShare from '#lib/components/AskShare.svelte';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { clock, parseDay, today } from '#lib/time.js';
	import { decideShare } from '#lib/share.js';
	import { localDateKey } from '#lib/utils.js';

	let share = $state<Share | null>(null);
	/** Counts the clicks: an answer from before one says nothing any more. */
	let clicks = 0;

	async function load() {
		const before = clicks;
		try {
			const next = await api.share();
			if (before === clicks) share = next;
		} catch {
			// The next round asks again.
		}
	}
	onMount(() => {
		load();
		const timer = setInterval(load, 5000);
		return () => clearInterval(timer);
	});

	async function set(on: boolean) {
		clicks++;
		const next = await decideShare(on);
		if (next) share = next;
		else load();
	}

	const date = (d: Date) =>
		d.toLocaleDateString('de-DE', { day: '2-digit', month: '2-digit', year: 'numeric' });
	const last = $derived.by(() => {
		if (!share?.last) return 'Bisher hat kein Agent deinen Tag gelesen.';
		const { at, by, day } = share.last;
		const when = localDateKey(new Date(at)) === today() ? 'heute' : `am ${date(new Date(at))}`;
		return `Zuletzt hat ${by} ${when} um ${clock(at)} den ${date(parseDay(day))} gelesen.`;
	});
</script>

{#if share && !share.asked}
	<div class="alert notice"><AskShare onanswer={set} /></div>
{:else if share}
	<div class="option">
		<label class="option__text" for="share-day">
			Agenten dürfen meinen Tag lesen
			<small>
				Ein Agent wie Claude bekommt auf Nachfrage Zeiten, Programme, Fenstertitel und das Projekt aus deinen
				Regeln, keine Bilder und nichts Privates. Das geht über den Server von ActaTempus, der es nicht
				speichert. Deine Buchungen werden auch ohne das übertragen.
			</small>
			<small>
				Der Agent braucht in ActaTempus auch das Recht „Vom Rechner lesen“ (Profil → Programme).
			</small>
			{#if share.on}
				<small class={['last', { wrong: share.problem }]} aria-live="polite">
					{share.problem ? `Gerade kommt keine Frage an: ${share.problem}` : last}
				</small>
			{/if}
		</label>
		<Switch id="share-day" bind:checked={() => share!.on, set} />
	</div>
{/if}

<style>
	.last {
		margin-top: var(--s-2);
		color: var(--ink);
	}
	.wrong {
		color: var(--danger);
	}
</style>
