<!-- Address and API key of ActaTempus. The key goes into the Windows
	Credential Manager and never comes back here. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { api, message, type Acta } from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { theClock } from '#lib/clock.svelte.js';

	let { onchange }: { onchange: () => void } = $props();

	let acta = $state<Acta | null>(null);
	let url = $state('');
	let key = $state('');
	let editing = $state(false);
	let busy = $state(false);
	let error = $state('');

	async function load() {
		try {
			acta = await api.acta();
			url = acta.url;
		} catch (e) {
			error = message(e);
		}
	}
	onMount(() => {
		load();
	});

	async function connect() {
		busy = true;
		error = '';
		try {
			acta = await api.connect(url, key);
			key = '';
			editing = false;
			toast.success('Mit ActaTempus verbunden');
			onchange();
		} catch (e) {
			error = message(e);
		}
		busy = false;
	}

	async function disconnect() {
		try {
			await api.disconnect();
			onchange();
		} catch (e) {
			toast.error(message(e));
		}
		load();
	}

	/** Working time comes from the Stempeluhr, but the key may not stamp. */
	const cannotClock = $derived(
		theClock.state?.mode === 'clock' && acta?.who != null && !acta.who.rights.includes('clock')
	);
	const expires = $derived(
		acta?.who?.key.expiresAt ? new Date(acta.who.key.expiresAt).toLocaleDateString('de-DE') : ''
	);
</script>

{#if acta?.hasKey && !editing}
	{#if acta.who}
		<div class="option">
			<div class="option__text">
				{acta.who.person.name}
				<small>
					{acta.who.organisation.name}, {acta.url}, Schlüssel „{acta.who.key.name}“{expires
						? ` gültig bis ${expires}`
						: ''}
				</small>
			</div>
			<span class="badge badge--green badge--dot">Verbunden</span>
		</div>
		{#if !acta.canBook}
			<div class="alert alert--danger">
				Dieser Schlüssel darf nur lesen. Zum Buchen und für die Uhr braucht er das Recht „Buchen“.
			</div>
		{/if}
		{#if cannotClock}
			<div class="alert notice">
				Um von hier aus zu stempeln, braucht der Schlüssel das Recht „Stempeln“. Einschalten kannst du es in
				ActaTempus unter Profil → API-Schlüssel, der Schlüssel selbst bleibt gleich.
			</div>
		{/if}
	{:else}
		<div class="alert alert--danger">{acta.error}</div>
	{/if}
	<div class="form-actions">
		<Button variant="outline" onclick={() => (editing = true)}>Ändern</Button>
		<Button variant="outline" onclick={disconnect}>Trennen</Button>
	</div>
{:else if acta}
	<form
		class="form-stack"
		autocomplete="off"
		onsubmit={(e) => {
			e.preventDefault();
			connect();
		}}
	>
		<div class="field">
			<label for="acta-url">Adresse</label>
			<Input id="acta-url" type="url" bind:value={url} />
		</div>
		<div class="field">
			<label for="acta-key">API-Schlüssel</label>
			<Input id="acta-key" type="password" placeholder="atk_…" bind:value={key} />
			<p class="field-hint">
				In ActaTempus unter Profil → API-Schlüssel anlegen, mit dem Recht „Buchen“ und für die Stempeluhr auch
				„Stempeln“. Er liegt danach in der Windows-Anmeldeinformationsverwaltung.
			</p>
		</div>
		{#if error}<div class="alert alert--danger">{error}</div>{/if}
		<div class="form-actions">
			<Button type="submit" disabled={busy || !url || !key}>
				{busy ? 'Prüft …' : 'Prüfen und verbinden'}
			</Button>
			{#if editing}
				<Button
					variant="outline"
					onclick={() => {
						editing = false;
						error = '';
						key = '';
					}}>Abbrechen</Button
				>
			{/if}
		</div>
	</form>
{:else if error}
	<div class="alert alert--danger">{error}</div>
{/if}
