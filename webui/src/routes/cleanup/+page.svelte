<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { api, message, type Storage } from '#lib/api.js';
	import * as AlertDialog from '#lib/components/ui/alert-dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { live } from '#lib/status.svelte.js';
	import { addDays, bytes, count, today } from '#lib/time.js';

	let from = $state('');
	let to = $state(addDays(today(), -30));
	let times = $state(false);
	let found = $state<Storage | null>(null);
	let asking = $state(false);
	let busy = $state('');
	let error = $state('');

	const storage = $derived(live.status?.storage);
	const span = $derived(
		from && to ? 'in diesem Zeitraum' : to ? 'bis zu diesem Tag' : from ? 'ab diesem Tag' : 'insgesamt'
	);

	$effect(() => {
		const [a, b] = [from, to];
		found = null;
		api
			.cleanupPreview(a, b)
			.then((s) => {
				if (a === from && b === to) [found, error] = [s, ''];
			})
			.catch((e) => {
				if (a === from && b === to) error = message(e);
			});
	});

	async function run(name: string, work: () => Promise<string>) {
		busy = name;
		try {
			toast.success(await work());
		} catch (e) {
			toast.error(message(e));
		}
		busy = '';
		live.refresh();
	}

	const remove = () =>
		run('delete', async () => {
			const { deleted } = await api.cleanup(from, to, times);
			found = await api.cleanupPreview(from, to);
			return `${count(deleted)} Bilder gelöscht`;
		});

	const vacuum = () =>
		run('vacuum', async () => {
			const before = storage?.bytes ?? 0;
			const after = await api.vacuum();
			return `${bytes(Math.max(0, before - after.bytes))} frei geworden`;
		});

	const zip = () =>
		run('zip', async () => {
			await api.exportZip();
			return 'Der Export läuft. Im Protokoll steht, wann er fertig ist.';
		});
</script>

<svelte:head><title>Aufräumen – ActaTempus Desktop</title></svelte:head>

<div class="page__header">
	<div>
		<h1 class="page__title">Aufräumen</h1>
		<p class="page__sub">
			{storage ? `${count(storage.count)} Bilder, ${bytes(storage.bytes)} auf der Platte` : ' '}
		</p>
	</div>
</div>

<div class="settings-layout">
	<section class="card">
		<h2 class="card__title">Bilder löschen</h2>
		<div class="form-stack mt">
			<div class="form-grid-2">
				<div class="field">
					<label for="from">Von</label>
					<Input id="from" type="date" bind:value={from} max={to || today()} />
					<p class="field-hint">Leer: seit der ersten Aufnahme</p>
				</div>
				<div class="field">
					<label for="to">Bis einschließlich</label>
					<Input id="to" type="date" bind:value={to} max={today()} />
					<p class="field-hint">Leer: bis jetzt</p>
				</div>
			</div>
			<label class="check">
				<input type="checkbox" bind:checked={times} />
				<span>
					Auch die erfassten Zeiten löschen
					<small>Sonst bleiben Programm, Fenstertitel und Uhrzeit für Tag und Statistik stehen.</small>
				</span>
			</label>
			{#if error}<div class="alert alert--danger">{error}</div>{/if}
			<div class="form-actions">
				<Button
					variant="destructive"
					disabled={busy !== '' || !found || (found.count === 0 && !times)}
					onclick={() => (asking = true)}
				>
					{busy === 'delete' ? 'Löscht …' : 'Löschen …'}
				</Button>
				{#if found}
					<span class="caption">{count(found.count)} Bilder, {bytes(found.bytes)} {span}</span>
				{/if}
			</div>
		</div>
	</section>

	<section class="card">
		<div class="option">
			<div class="option__text">
				Speicherplatz freigeben
				<small>Gelöschte Bilder machen die Datei erst dadurch kleiner. Das kann einige Minuten dauern.</small>
			</div>
			<Button variant="outline" disabled={busy !== ''} onclick={vacuum}>
				{busy === 'vacuum' ? 'Läuft …' : 'Freigeben'}
			</Button>
		</div>
		<div class="option">
			<div class="option__text">
				Als ZIP exportieren
				<small>Alle Bilder als einzelne Dateien, in den Ordner der Aufnahmen.</small>
			</div>
			<Button variant="outline" disabled={busy !== '' || !storage?.count} onclick={zip}>Exportieren</Button>
		</div>
	</section>
</div>

<AlertDialog.Root bind:open={asking}>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>{count(found?.count ?? 0)} Bilder löschen?</AlertDialog.Title>
			<AlertDialog.Description>
				Das lässt sich nicht rückgängig machen.
				{times ? 'Auch die erfassten Zeiten dieses Zeitraums verschwinden.' : ''}
			</AlertDialog.Description>
		</AlertDialog.Header>
		<AlertDialog.Footer>
			<AlertDialog.Cancel>Abbrechen</AlertDialog.Cancel>
			<AlertDialog.Action
				onclick={() => {
					asking = false;
					remove();
				}}>Löschen</AlertDialog.Action
			>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>

<style>
	.mt {
		margin-top: var(--s-4);
	}
	.check {
		display: flex;
		gap: 10px;
		font-size: 14px;
		cursor: pointer;
	}
	.check input {
		margin-top: 4px;
		accent-color: var(--wine);
	}
	.check small {
		display: block;
		font-size: 12px;
		color: var(--slate);
	}
</style>
