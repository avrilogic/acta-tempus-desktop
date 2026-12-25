<!-- One out of a few. Never a native select (see forms.test.ts). -->
<script lang="ts">
	import * as Select from '#lib/components/ui/select/index.js';

	let {
		value = $bindable(),
		options,
		...rest
	}: {
		value: string;
		options: readonly (readonly [value: string, name: string])[];
		id?: string;
		size?: 'sm' | 'default';
		class?: string;
		'aria-label'?: string;
	} = $props();

	const name = $derived(options.find(([v]) => v === value)?.[1] ?? value);
</script>

<Select.Root type="single" bind:value items={options.map(([value, label]) => ({ value, label }))}>
	<Select.Trigger {...rest}><span class="truncate">{name}</span></Select.Trigger>
	<Select.Content>
		{#each options as [v, label] (v)}<Select.Item value={v} {label} />{/each}
	</Select.Content>
</Select.Root>
