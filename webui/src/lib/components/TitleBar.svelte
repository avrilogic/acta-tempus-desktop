<!-- The title bar of the large window. Windows treats the area as its own: drag
	it, dock the window at an edge, double-click to maximise. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { runtime } from '#lib/program.js';

	let maximised = $state(false);

	const minimise = async () => (await runtime()).Window.Minimise();
	const toggle = async () => (await runtime()).Window.ToggleMaximise();
	const close = async () => (await runtime()).Window.Close();

	onMount(() => {
		let off = () => {};
		runtime().then(({ Events, Window }) => {
			const look = async () => (maximised = await Window.IsMaximised());
			const { WindowMaximise, WindowUnMaximise, WindowRestore } = Events.Types.Common;
			const offs = [WindowMaximise, WindowUnMaximise, WindowRestore].map((name) => Events.On(name, look));
			off = () => offs.forEach((stop) => stop());
			look();
		});
		return () => off();
	});
</script>

<header class="bar window-drag">
	<button type="button" aria-label="Minimieren" title="Minimieren" onclick={minimise}>
		<svg viewBox="0 0 10 10"><path d="M0 5.5h10" /></svg>
	</button>
	<button
		type="button"
		aria-label={maximised ? 'Verkleinern' : 'Maximieren'}
		title={maximised ? 'Verkleinern' : 'Maximieren'}
		onclick={toggle}
	>
		<svg viewBox="0 0 10 10">
			{#if maximised}
				<path d="M.5 2.5h7v7h-7zM2.5 2.5v-2h7v7h-2" />
			{:else}
				<path d="M.5.5h9v9h-9z" />
			{/if}
		</svg>
	</button>
	<button type="button" class="close" aria-label="Schließen" title="Schließen, die Aufnahme läuft weiter" onclick={close}>
		<svg viewBox="0 0 10 10"><path d="M.5.5l9 9M9.5.5l-9 9" /></svg>
	</button>
</header>

<style>
	.bar {
		display: flex;
		justify-content: flex-end;
		height: 34px;
		/* The upper edge stays free to change the height of the window. */
		border-top: 4px solid var(--paper);
		background: var(--paper);
	}
	button {
		display: grid;
		place-items: center;
		width: 46px;
		height: 34px;
		margin-top: -4px;
		padding: 0;
		border: 0;
		background: transparent;
		color: var(--slate);
	}
	button:hover {
		background: var(--wine-tint);
		color: var(--wine-deep);
	}
	.close:hover {
		background: #c42b1c;
		color: var(--white);
	}
	button:focus-visible {
		outline-offset: -3px;
	}
	svg {
		width: 10px;
		height: 10px;
		fill: none;
		stroke: currentColor;
	}
</style>
