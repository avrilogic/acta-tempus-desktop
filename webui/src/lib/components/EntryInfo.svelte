<!-- One booking, to look at and to take back. -->
<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { api, message, type Entry } from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { theClock } from '#lib/clock.svelte.js';
	import { clock, dayLabel, hours } from '#lib/time.js';
	import { localDateKey } from '#lib/utils.js';

	let { entry = $bindable(), onundone }: { entry: Entry | null; onundone: () => void } = $props();

	let busy = $state(false);

	async function undo() {
		if (!entry) return;
		busy = true;
		try {
			await api.unbook(entry.id);
			toast.success('Buchung zurückgenommen');
			entry = null;
			theClock.refresh();
			onundone();
		} catch (e) {
			toast.error(message(e));
		}
		busy = false;
	}

	async function openActa() {
		await api.openActa().catch((e) => toast.error(message(e)));
	}
</script>

<Dialog.Root bind:open={() => entry !== null, (open) => !open && (entry = null)}>
	<Dialog.Content class="p-6 sm:max-w-md">
		{#if entry}
			<Dialog.Header>
				<Dialog.Title class="text-base font-bold">{entry.project}</Dialog.Title>
				<Dialog.Description class="text-sm">
					{dayLabel(localDateKey(new Date(entry.start)))}, {clock(entry.start)}–{entry.timer
						? 'jetzt'
						: clock(entry.end)}, {hours((entry.end - entry.start) / 1000)} h
				</Dialog.Description>
			</Dialog.Header>
			{#if entry.customer || entry.activity || entry.description}
				<div class="about">
					{#if entry.customer || entry.activity}
						<p class="sub">{[entry.customer, entry.activity].filter(Boolean).join(' · ')}</p>
					{/if}
					{#if entry.description}<p>{entry.description}</p>{/if}
				</div>
			{/if}
			{#if entry.timer}
				<p class="sub">Die Uhr läuft. Anhalten kannst du sie links in der Seitenleiste.</p>
			{:else if entry.waiting}
				<p class="sub">Geht an ActaTempus, sobald es erreichbar ist.</p>
			{:else}
				<div class="form-actions">
					{#if entry.mine}
						<Button variant="outline" disabled={busy} onclick={undo}>Zurücknehmen</Button>
					{/if}
					<Button variant="outline" onclick={openActa}>In ActaTempus öffnen</Button>
				</div>
			{/if}
		{/if}
	</Dialog.Content>
</Dialog.Root>

<style>
	.about {
		font-size: 14px;
	}
	.about p,
	.sub {
		margin: 0;
		overflow-wrap: anywhere;
	}
	.sub {
		font-size: 13px;
		color: var(--slate);
	}
	.about .sub {
		margin-bottom: 4px;
	}
</style>
