<!-- Pictures that go with a booking, small. -->
<script lang="ts">
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import { Cancel01Icon } from '@hugeicons/core-free-icons';
	import { api, type Pin } from '#lib/api.js';
	import { clock } from '#lib/time.js';

	let { pins, onremove }: { pins: Pin[]; onremove: (pin: Pin) => void } = $props();
</script>

<ul>
	{#each pins as pin (pin.id)}
		<li>
			<a href="/gallery?at={pin.at}" title="In der Galerie zeigen">
				<img src={api.pinImage(pin.id)} alt="Bild von {clock(pin.at)}" />
			</a>
			<button type="button" aria-label="Bild von {clock(pin.at)} nicht mitgeben" onclick={() => onremove(pin)}>
				<HugeiconsIcon icon={Cancel01Icon} size={11} strokeWidth={2.5} />
			</button>
		</li>
	{/each}
</ul>

<style>
	ul {
		display: flex;
		flex-wrap: wrap;
		gap: var(--s-2);
		margin: var(--s-3) 0 0;
		padding: 0;
		list-style: none;
	}
	li {
		position: relative;
	}
	a {
		display: block;
		border-radius: var(--r-2);
		box-shadow: 0 0 0 1px var(--line-strong);
		overflow: hidden;
	}
	img {
		display: block;
		width: 128px;
		height: 72px;
		object-fit: cover;
	}
	button {
		position: absolute;
		top: -6px;
		right: -6px;
		display: flex;
		align-items: center;
		justify-content: center;
		width: 20px;
		height: 20px;
		padding: 0;
		border: none;
		border-radius: 50%;
		background: var(--ink);
		box-shadow: 0 0 0 2px var(--white);
		color: var(--white);
	}
</style>
