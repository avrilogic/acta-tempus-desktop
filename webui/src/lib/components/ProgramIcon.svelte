<!-- The icon of a program; its first letter while there is none. The name
     always stands beside it. -->
<script lang="ts">
	import { programs } from '#lib/programs.svelte.js';

	let { name, size = 18 }: { name: string; size?: number } = $props();
	const src = $derived(programs.icon(name));
</script>

{#if src}
	<img {src} alt="" width={size} height={size} />
{:else}
	<span style="width:{size}px;height:{size}px;font-size:{Math.round(size * 0.6)}px" aria-hidden="true">
		{name.slice(0, 1).toUpperCase()}
	</span>
{/if}

<style>
	img {
		flex-shrink: 0;
		object-fit: contain;
	}
	span {
		display: inline-flex;
		flex-shrink: 0;
		align-items: center;
		justify-content: center;
		border-radius: 4px;
		background: var(--teal-tint);
		color: var(--slate);
		font-weight: 700;
		line-height: 1;
	}
</style>
