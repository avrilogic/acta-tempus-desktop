<script lang="ts">
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { api, message, type Catalog, type Config } from '#lib/api.js';
	import ActaConnection from '#lib/components/ActaConnection.svelte';
	import Choose from '#lib/components/Choose.svelte';
	import Rules from '#lib/components/Rules.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { live } from '#lib/status.svelte.js';

	let config = $state<Config | null>(null);
	let saved = $state('');
	let autostart = $state(false);
	let catalog = $state<Catalog>({ projects: [], activities: [] });
	let busy = $state(false);
	let error = $state('');

	const changed = $derived(config !== null && JSON.stringify(config) !== saved);
	const days = [
		[1, 'Mo'],
		[2, 'Di'],
		[3, 'Mi'],
		[4, 'Do'],
		[5, 'Fr'],
		[6, 'Sa'],
		[0, 'So']
	] as const;

	const loadCatalog = () =>
		api
			.catalog(true)
			.then((c) => (catalog = c))
			.catch(() => (catalog = { projects: [], activities: [] }));

	function take(c: Config) {
		config = c;
		saved = JSON.stringify(c);
	}

	onMount(async () => {
		loadCatalog();
		try {
			take(await api.config());
			autostart = (await api.autostart()).enabled;
		} catch (e) {
			error = message(e);
		}
		document.getElementById(location.hash.slice(1))?.scrollIntoView();
	});

	async function save() {
		if (!config) return;
		busy = true;
		try {
			const { config: kept, restart } = await api.saveConfig(config);
			take(kept);
			error = '';
			toast.success(restart ? 'Gespeichert. Der neue Ordner gilt ab dem nächsten Start.' : 'Gespeichert');
		} catch (e) {
			error = message(e);
		}
		busy = false;
	}

	async function setAutostart(on: boolean) {
		try {
			await api.setAutostart(on);
			autostart = on;
		} catch (e) {
			toast.error(message(e));
		}
	}

	async function pickFolder() {
		try {
			const { folder } = await api.pickFolder();
			if (folder && config) config.outputDir = folder;
		} catch (e) {
			toast.error(message(e));
		}
	}

	function toggleDay(day: number) {
		if (!config) return;
		config.scheduleDays = config.scheduleDays.includes(day)
			? config.scheduleDays.filter((d) => d !== day)
			: [...config.scheduleDays, day].sort();
	}
</script>

<svelte:head><title>Einstellungen – ActaTempus Desktop</title></svelte:head>

{#snippet number(
	key: 'intervalSeconds' | 'jpegQuality' | 'changeThreshold' | 'idleTimeoutMinutes' | 'retentionDays' | 'activityRetentionDays' | 'blockGapMinutes' | 'blockMinMinutes',
	title: string,
	hint: string,
	unit: string,
	min: number,
	max?: number,
	step = 1
)}
	<div class="option">
		<label class="option__text" for={key}>{title}<small>{hint}</small></label>
		<div class="option__field">
			<Input id={key} type="number" class="w-[88px] num" {min} {max} {step} bind:value={config![key]} />
			<span class="unit">{unit}</span>
		</div>
	</div>
{/snippet}

<div class="page__header">
	<div>
		<h1 class="page__title">Einstellungen</h1>
		<p class="page__sub">{live.status ? `ActaTempus Desktop ${live.status.version}` : ' '}</p>
	</div>
</div>

<div class="settings-layout">
	<section class="card" id="acta">
		<h2 class="card__title gap">ActaTempus</h2>
		<ActaConnection onchange={loadCatalog} />
	</section>

	<section class="card">
		<h2 class="card__title gap">Regeln für Projekte</h2>
		<Rules {catalog} />
	</section>

	{#if config}
		<form
			class="stack"
			onsubmit={(e) => {
				e.preventDefault();
				save();
			}}
		>
			<section class="card">
				<h2 class="card__title">Zeiterfassung</h2>
				{@render number('idleTimeoutMinutes', 'Pause nach', 'So lange keine Maus und keine Taste, dann zählt die Zeit nicht. 0 schaltet das ab.', 'min', 0)}
				{@render number('blockGapMinutes', 'Neuer Block nach', 'Eine Lücke dieser Länge trennt zwei Blöcke.', 'min', 1)}
				{@render number('blockMinMinutes', 'Kürzester Block', 'Kürzeres kommt zum Block daneben.', 'min', 1)}
				{@render number('activityRetentionDays', 'Zeiten behalten', 'Programm, Fenstertitel und Uhrzeit. 0 behält sie für immer.', 'Tage', 0)}
			</section>

			<section class="card">
				<h2 class="card__title">Aufnahme</h2>
				{@render number('intervalSeconds', 'Bild alle', 'Gespeichert wird nur, wenn sich etwas geändert hat.', 's', 1)}
				{@render number('changeThreshold', 'Schwelle für Änderungen', 'Kleiner speichert öfter.', '', 0, 255, 0.1)}
				{@render number('jpegQuality', 'Bildqualität', 'Mehr Qualität braucht mehr Platz.', '%', 1, 100)}
				<div class="option">
					<label class="option__text" for="scale">Bildgröße<small>Anteil der Auflösung des Bildschirms.</small></label>
					<Choose
						id="scale"
						class="w-32"
						options={[...new Set([1, 0.75, 0.5, 0.25, config.scaleFactor])]
							.sort((a, b) => b - a)
							.map((f) => [String(f), `${Math.round(f * 100)} %`] as const)}
						bind:value={() => String(config!.scaleFactor), (v) => (config!.scaleFactor = Number(v))}
					/>
				</div>
				<div class="option">
					<label class="option__text" for="stitch"
						>Bildschirme zusammenfügen<small>Ein Bild für alle statt eines pro Bildschirm.</small></label
					>
					<Switch id="stitch" bind:checked={config.stitchMonitors} />
				</div>
				{@render number('retentionDays', 'Bilder behalten', '0 behält sie für immer.', 'Tage', 0)}
				<div class="option">
					<label class="option__text" for="folder">Ordner<small>Gilt ab dem nächsten Start.</small></label>
					<div class="option__field">
						<Input id="folder" class="w-[230px]" bind:value={config.outputDir} />
						<Button variant="outline" onclick={pickFolder}>Wählen</Button>
						<Button variant="outline" onclick={() => api.openFolder().catch((e) => toast.error(message(e)))}
							>Öffnen</Button
						>
					</div>
				</div>
			</section>

			<section class="card">
				<div class="option">
					<label class="option__text" for="schedule"
						>Nur zu bestimmten Zeiten aufnehmen<small>Außerhalb entstehen weder Bilder noch Zeiten.</small></label
					>
					<Switch id="schedule" bind:checked={config.scheduleEnabled} />
				</div>
				{#if config.scheduleEnabled}
					<div class="option">
						<div class="days" role="group" aria-label="Tage">
							{#each days as [n, name] (n)}
								<button
									type="button"
									class={['day', { on: config.scheduleDays.includes(n) }]}
									aria-pressed={config.scheduleDays.includes(n)}
									onclick={() => toggleDay(n)}>{name}</button
								>
							{/each}
						</div>
						<div class="option__field">
							<Input type="time" class="w-[105px]" aria-label="Von" bind:value={config.scheduleFrom} />
							bis
							<Input type="time" class="w-[105px]" aria-label="Bis" bind:value={config.scheduleTo} />
						</div>
					</div>
				{/if}
			</section>

			{#if changed || error}
				<div class="save card">
					{#if error}<span class="wrong">{error}</span>{:else}<span>Noch nicht gespeichert</span>{/if}
					<Button variant="outline" onclick={() => ((config = JSON.parse(saved)), (error = ''))}>Verwerfen</Button>
					<Button type="submit" disabled={busy || !changed}>Speichern</Button>
				</div>
			{/if}
		</form>
	{/if}

	<section class="card">
		<div class="option">
			<label class="option__text" for="autostart"
				>Mit Windows starten<small>Das Programm nimmt dann ohne Fenster auf.</small></label
			>
			<Switch id="autostart" bind:checked={() => autostart, setAutostart} />
		</div>
		<div class="option">
			<div class="option__text">
				Uhr anhalten oder weiterlaufen lassen<small>Tastenkürzel, geht in jedem Programm. Ohne laufende Uhr
				beginnt die letzte Aufgabe.</small>
			</div>
			<span class="num">Strg+Umschalt+U</span>
		</div>
		<div class="option">
			<div class="option__text">Aufnahme pausieren<small>Tastenkürzel, geht in jedem Programm.</small></div>
			<span class="num">Strg+Umschalt+R</span>
		</div>
	</section>
</div>

<style>
	.settings-layout {
		max-width: 760px;
	}
	.gap {
		margin-bottom: var(--s-4);
	}
	.unit {
		width: 32px;
	}
	.days {
		display: flex;
		gap: 4px;
	}
	.day {
		width: 38px;
		height: 32px;
		border: 1px solid var(--line);
		border-radius: var(--r-2);
		background: var(--white);
		font-size: 13px;
		font-weight: 600;
		color: var(--slate);
	}
	.day.on {
		border-color: var(--wine);
		background: var(--wine);
		color: var(--white);
	}
	.save {
		position: sticky;
		bottom: 0;
		z-index: 5;
		display: flex;
		align-items: center;
		gap: var(--s-2);
		padding: var(--s-3) var(--s-5);
		box-shadow: var(--shadow-lg);
		font-size: 13px;
	}
	.save span {
		margin-right: auto;
	}
	.wrong {
		color: var(--danger);
	}
</style>
