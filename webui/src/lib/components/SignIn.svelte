<!-- Signing in to ActaTempus: why, the button, and what one sees until the
	browser is through. It stands in a card, across a notice (wide) or on the blue
	of the clock (dark). -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { toast } from 'svelte-sonner';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { theSignIn } from '#lib/signin.svelte.js';

	let {
		why = '',
		url = '',
		dark = false,
		wide = false
	}: { why?: string; url?: string; dark?: boolean; wide?: boolean } = $props();

	const now = $derived(theSignIn.state);
	const main = $derived(dark ? 'h-8 w-full bg-white px-2 text-[var(--wine-deep)] hover:bg-[var(--wine-tint)]' : '');
	const other = $derived(
		dark ? 'h-8 w-full border-white/30 bg-transparent px-2 text-white hover:border-white/30 hover:bg-white/10' : ''
	);

	// It may have begun in the other window.
	onMount(() => {
		theSignIn.refresh();
	});

	async function copy() {
		try {
			await navigator.clipboard.writeText(now.address);
			toast.success('Adresse kopiert');
		} catch {
			toast.error('Das Kopieren hat nicht geklappt.');
		}
	}
</script>

<div class={['signin', { dark, wide }]}>
	{#if now.phase === 'waiting'}
		<p class="state" role="status">Im Browser geht es weiter …</p>
		{#if now.address}
			<p class="hint">Kein Browser zu sehen? Kopiere diese Adresse und öffne sie selbst.</p>
			<div class="buttons address">
				{#if !dark}<Input class="flex-1" readonly aria-label="Adresse zum Anmelden" value={now.address} />{/if}
				<Button variant="outline" class={other} onclick={copy}>Adresse kopieren</Button>
			</div>
		{/if}
		<div class="buttons">
			<Button variant="outline" class={other} disabled={theSignIn.busy} onclick={() => theSignIn.reopen()}>
				Browser noch einmal öffnen
			</Button>
			<Button variant="outline" class={other} disabled={theSignIn.busy} onclick={() => theSignIn.cancel()}>
				Abbrechen
			</Button>
		</div>
	{:else}
		{#if why}<p class="why">{why}</p>{/if}
		{#if now.phase === 'failed'}
			<p class="wrong" role="alert">
				{now.error}
				{#if now.keyOnly && page.url.pathname !== '/settings'}
					<a href="/settings#acta">Schlüssel eingeben</a>
				{/if}
			</p>
		{/if}
		<div class="buttons">
			<Button class={main} disabled={theSignIn.busy} onclick={() => theSignIn.start(url)}>
				{theSignIn.busy ? 'Einen Moment …' : 'Mit ActaTempus anmelden'}
			</Button>
		</div>
	{/if}
</div>

<style>
	.signin {
		display: flex;
		flex-direction: column;
		gap: var(--s-3);
		font-size: 13px;
	}
	p {
		margin: 0;
		font-size: inherit;
		line-height: 1.45;
		color: inherit;
	}
	.state {
		font-weight: 600;
	}
	.hint {
		color: var(--slate);
	}
	.wrong {
		color: var(--danger);
	}
	.wrong a {
		font-weight: 600;
		text-decoration: underline;
		text-underline-offset: 2px;
	}
	.buttons {
		display: flex;
		flex-wrap: wrap;
		gap: var(--s-2);
	}
	.wide {
		flex-flow: row wrap;
		align-items: center;
		justify-content: space-between;
	}
	.wide .why,
	.wide .state {
		flex: 1 1 320px;
	}
	.wide .hint,
	.wide .wrong,
	.wide .address {
		flex-basis: 100%;
	}
	.dark {
		gap: var(--s-2);
		font-size: 12px;
	}
	.dark .why,
	.dark .state {
		font-size: 13px;
	}
	.dark .hint {
		color: rgba(255, 255, 255, 0.78);
	}
	.dark .wrong {
		color: #ffd27a;
	}
</style>
