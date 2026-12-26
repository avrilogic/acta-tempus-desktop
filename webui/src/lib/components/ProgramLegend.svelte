<!-- Which color is which program. Choosing one lets only its marks stand out. -->
<script lang="ts">
	import ProgramIcon from '#lib/components/ProgramIcon.svelte';
	import { programs } from '#lib/programs.svelte.js';

	let {
		names,
		focus = $bindable('')
	}: {
		/** The longest first. */
		names: string[];
		/** The chosen program, or '' for all. */
		focus: string;
	} = $props();

	const colored = $derived(names.filter(programs.colored));
	const others = $derived(names.filter((n) => !programs.colored(n)));
</script>

<div class="legend">
	{#each colored as name (name)}
		<button type="button" aria-pressed={focus === name} onclick={() => (focus = focus === name ? '' : name)}>
			<i style="background:{programs.color(name)}"></i>
			<ProgramIcon {name} size={16} />
			{name}
		</button>
	{/each}
	{#if others.length}
		<span title={others.join(', ')}><i style="background:var(--program-0)"></i>{others.length} andere</span>
	{/if}
</div>

<style>
	.legend {
		display: flex;
		flex-wrap: wrap;
		gap: 2px;
		min-width: 0;
		font-size: 12px;
	}
	button,
	span {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		padding: 3px 8px;
		border: none;
		border-radius: var(--r-2);
		background: none;
		color: var(--ink);
		white-space: nowrap;
	}
	span {
		color: var(--slate);
	}
	button:hover {
		background: var(--paper-2);
	}
	button[aria-pressed='true'] {
		background: var(--wine-tint);
		font-weight: 600;
	}
	i {
		width: 10px;
		height: 10px;
		border-radius: 3px;
	}
</style>
