<!-- The small window at the tray icon: the clock, and what to start with one
	click. Everything else is in the large window. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { beforeNavigate } from '$app/navigation';
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import { ArrowUpRight01Icon, PauseIcon, PlayIcon } from '@hugeicons/core-free-icons';
	import ClockCard from '#lib/components/ClockCard.svelte';
	import StartForm from '#lib/components/StartForm.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { theClock } from '#lib/clock.svelte.js';
	import { inProgram, runtime } from '#lib/program.js';
	import { live, modeText } from '#lib/status.svelte.js';

	let height = $state(0);
	let opened = $state(0);

	const now = $derived(theClock.state);
	const mode = $derived(live.status?.recorder.mode);

	$effect(() => {
		// Not before there is something to see.
		if (inProgram && now && height) runtime().then(({ Events }) => Events.Emit('fit', height));
	});

	onMount(() => {
		// The window is only hidden in between. It comes back as new.
		const shown = () => {
			if (document.visibilityState === 'visible') opened++;
		};
		document.addEventListener('visibilitychange', shown);
		return () => document.removeEventListener('visibilitychange', shown);
	});

	const open = (page: string) => runtime().then(({ Events }) => Events.Emit('open', page));

	// Links lead to the large window.
	beforeNavigate(({ to, cancel }) => {
		if (!inProgram || !to) return;
		cancel();
		open(to.url.pathname + to.url.hash);
	});
</script>

<svelte:head><title>Uhr – ActaTempus Desktop</title></svelte:head>

<div class="quick" bind:offsetHeight={height}>
	<ClockCard quick />
	{#if now?.connected && now.canBook && !now.elsewhere}
		<div class="tasks">
			{#key opened}<StartForm folded />{/key}
		</div>
	{/if}
	<footer>
		{#if mode}
			<button
				type="button"
				class="recorder"
				title={mode === 'paused' ? 'Aufnahme fortsetzen' : 'Aufnahme pausieren'}
				onclick={() => live.togglePause()}
			>
				<HugeiconsIcon icon={mode === 'paused' ? PlayIcon : PauseIcon} size={14} strokeWidth={2} />
				{modeText[mode]}
			</button>
		{/if}
		<Button href="/" class="open">Öffnen<HugeiconsIcon icon={ArrowUpRight01Icon} strokeWidth={2} /></Button>
	</footer>
</div>

<style>
	.quick {
		display: flex;
		flex-direction: column;
		background: var(--white);
	}
	.tasks {
		display: flex;
		flex-direction: column;
		gap: var(--s-3);
		padding: var(--s-4) var(--s-5);
	}
	footer {
		position: sticky;
		bottom: 0;
		display: flex;
		align-items: center;
		gap: var(--s-3);
		padding: var(--s-3) var(--s-5);
		border-top: 1px solid var(--line);
		background: var(--paper);
	}
	.recorder {
		display: flex;
		align-items: center;
		gap: 6px;
		padding: 6px 0;
		border: 0;
		background: transparent;
		font-size: 12px;
		color: var(--slate);
	}
	.recorder:hover {
		color: var(--wine);
	}
	footer :global(.open) {
		flex: 1;
		max-width: 180px;
		margin-left: auto;
	}
</style>
