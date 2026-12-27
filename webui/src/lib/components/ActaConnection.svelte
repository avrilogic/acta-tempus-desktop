<!-- The connection to ActaTempus. One signs in in the browser; address and key
	by hand are for the few who need them. No key ever comes back here. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import { ArrowDown01Icon } from '@hugeicons/core-free-icons';
	import { toast } from 'svelte-sonner';
	import { api, message, type Acta } from '#lib/api.js';
	import ShareDay from '#lib/components/ShareDay.svelte';
	import SignIn from '#lib/components/SignIn.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { theClock } from '#lib/clock.svelte.js';
	import { theSignIn } from '#lib/signin.svelte.js';

	let { onchange }: { onchange: () => void } = $props();

	let acta = $state<Acta | null>(null);
	let url = $state('');
	let key = $state('');
	/** Whether the fields are unfolded; null until the person decides. */
	let unfolded = $state<boolean | null>(null);
	let busy = $state(false);
	let error = $state('');

	const waiting = $derived(theSignIn.state.phase === 'waiting');
	const byHand = $derived(unfolded ?? theSignIn.state.keyOnly);
	/** A server that just does not answer needs no new sign-in. */
	const signIn = $derived(!acta?.hasKey || acta.expired || waiting || theSignIn.state.phase === 'failed');

	async function load() {
		try {
			acta = await api.acta();
			url = acta.url;
			error = '';
		} catch (e) {
			error = message(e);
		}
	}
	onMount(() => {
		load();
	});

	// Connected, or not any more, wherever that happened.
	let seen = '';
	$effect(() => {
		if (!theClock.state) return;
		const now = `${theSignIn.worked} ${theClock.state.connected} ${theClock.state.expired}`;
		if (now === seen) return;
		const first = seen === '';
		seen = now;
		if (first) return;
		load();
		onchange();
	});

	async function connect() {
		busy = true;
		error = '';
		try {
			acta = await api.connect(url, key);
			[key, unfolded] = ['', null];
			toast.success('Mit ActaTempus verbunden');
			onchange();
			theClock.refresh();
		} catch (e) {
			error = message(e);
		}
		busy = false;
	}

	async function disconnect() {
		try {
			await api.disconnect();
			onchange();
			theClock.refresh();
		} catch (e) {
			toast.error(message(e));
		}
		load();
	}

	const why = $derived.by(() => {
		if (acta?.expired) return 'Deine Anmeldung bei ActaTempus gilt nicht mehr. Melde dich noch einmal an.';
		if (acta?.hasKey) return '';
		return 'Melde dich an, dann buchst du von hier und steuerst die Uhr. Dein Browser öffnet sich, dort erlaubst du die Verbindung.';
	});

	/** Working time comes from the Stempeluhr, but the key may not stamp. */
	const cannotClock = $derived(
		theClock.state?.mode === 'clock' && acta?.who != null && !acta.who.rights.includes('clock')
	);
	/** What a person who made the key wants to know about it. */
	const aboutKey = $derived.by(() => {
		if (!acta?.who || acta.signedIn) return '';
		const { name, expiresAt } = acta.who.key;
		const until = expiresAt ? ` gültig bis ${new Date(expiresAt).toLocaleDateString('de-DE')}` : '';
		return `, Schlüssel „${name}“${until}`;
	});
</script>

{#if acta?.who}
	<div class="option">
		<div class="option__text">
			{acta.who.person.name}
			<small>{acta.who.organisation.name}, {acta.url}{aboutKey}</small>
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
	<ShareDay />
	<div class="form-actions">
		<Button variant="outline" onclick={disconnect}>Trennen</Button>
	</div>
{:else if acta}
	<div class="connect">
		{#if !waiting}
			{#if acta.hasKey && !acta.expired}<div class="alert alert--danger">{acta.error}</div>{/if}
		{/if}
		{#if signIn}
			<SignIn {why} url={byHand ? url : ''} />
		{/if}

		{#if !waiting}
			<div class="by-hand">
				<button type="button" class="fold" aria-expanded={byHand} onclick={() => (unfolded = !byHand)}>
					Eigener Server oder API-Schlüssel
					<HugeiconsIcon icon={ArrowDown01Icon} size={16} strokeWidth={2} class={byHand ? 'rotate-180' : ''} />
				</button>
				{#if byHand}
					<form
						class="field"
						autocomplete="off"
						onsubmit={(e) => {
							e.preventDefault();
							theSignIn.start(url);
						}}
					>
						<label for="acta-url">Adresse</label>
						<div class="line">
							<Input id="acta-url" type="url" bind:value={url} />
							<Button type="submit" variant="outline" disabled={theSignIn.busy || !url}>Anmelden</Button>
						</div>
					</form>
					<form
						class="field"
						autocomplete="off"
						onsubmit={(e) => {
							e.preventDefault();
							connect();
						}}
					>
						<label for="acta-key">API-Schlüssel</label>
						<div class="line">
							<Input id="acta-key" type="password" placeholder="atk_…" bind:value={key} />
							<Button type="submit" variant="outline" disabled={busy || !url || !key}>
								{busy ? 'Prüft …' : 'Verbinden'}
							</Button>
						</div>
						<p class="field-hint">
							Statt dich anzumelden, kannst du in ActaTempus unter Profil → API-Schlüssel einen anlegen: mit dem
							Recht „Buchen“ und für die Stempeluhr auch „Stempeln“.
						</p>
						{#if error}<div class="alert alert--danger">{error}</div>{/if}
					</form>
				{/if}
			</div>
		{/if}
		{#if acta.hasKey}
			{#if !acta.expired}<ShareDay />{/if}
			<div class="form-actions">
				<Button variant="outline" onclick={disconnect}>Trennen</Button>
			</div>
		{/if}
	</div>
{:else if error}
	<div class="alert alert--danger">{error}</div>
{/if}

<style>
	.connect,
	.by-hand {
		display: flex;
		flex-direction: column;
		gap: var(--s-4);
	}
	.fold {
		display: flex;
		align-items: center;
		gap: 4px;
		align-self: flex-start;
		padding: 0;
		border: 0;
		background: transparent;
		font-size: 13px;
		color: var(--slate);
	}
	.fold:hover {
		color: var(--wine);
	}
	.by-hand .field {
		display: flex;
		flex-direction: column;
		gap: var(--s-2);
	}
</style>
