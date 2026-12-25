<!-- Searchable project picker, grouped by customer. From ActaTempus
	(src/lib/components/ProjectCombobox.svelte), for the shape its MCP service
	gives. -->
<script lang="ts">
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import { UnfoldMoreIcon } from '@hugeicons/core-free-icons';
	import * as Popover from '#lib/components/ui/popover/index.js';
	import * as Command from '#lib/components/ui/command/index.js';
	import type { Project } from '#lib/api.js';

	let {
		projects,
		value = $bindable(''),
		fallback = '',
		id
	}: {
		projects: Project[];
		value?: string;
		/** Name to show while the list does not know the chosen project. */
		fallback?: string;
		id?: string;
	} = $props();

	let open = $state(false);

	const internal = 'Intern';
	const groups = $derived.by(() => {
		const map = new Map<string, Project[]>();
		for (const p of projects) {
			const key = p.customer ?? internal;
			map.set(key, [...(map.get(key) ?? []), p]);
		}
		return [...map.entries()];
	});
	const selected = $derived(projects.find((p) => p.id === value));
	const initials = (p: Project | undefined) =>
		p?.customer
			? p.customer
					.split(/\s+/)
					.slice(0, 2)
					.map((w) => w[0])
					.join('')
					.toUpperCase()
			: 'IN';
</script>

<Popover.Root bind:open>
	<Popover.Trigger>
		{#snippet child({ props })}
			<button
				{...props}
				{id}
				type="button"
				class="combo-trigger"
				role="combobox"
				aria-expanded={open}
				aria-label="Projekt"
			>
				{#if value}
					<span class="avatar-box sm" style="background:var(--wine)">{initials(selected)}</span>
					<span class="combo-trigger__label">{selected?.title ?? fallback}</span>
				{:else}
					<span class="combo-trigger__placeholder">Projekt wählen</span>
				{/if}
				<HugeiconsIcon icon={UnfoldMoreIcon} size={14} class="combo-trigger__chev" />
			</button>
		{/snippet}
	</Popover.Trigger>
	<Popover.Content align="start" class="w-[min(360px,calc(100vw-24px))] p-0">
		<Command.Root>
			<Command.Input placeholder="Projekt suchen" />
			<Command.List class="max-h-72">
				<Command.Empty>Kein Projekt gefunden.</Command.Empty>
				{#each groups as [group, items] (group)}
					<Command.Group heading={group}>
						{#each items as p (p.id)}
							<Command.Item
								value={`${p.title} ${p.customer ?? internal} ${p.id}`}
								onSelect={() => {
									value = p.id;
									open = false;
								}}
								data-checked={p.id === value}
							>
								<span class="avatar-box sm" style="background:var(--wine)">{initials(p)}</span>
								<span class="truncate font-semibold">{p.title}</span>
							</Command.Item>
						{/each}
					</Command.Group>
				{/each}
			</Command.List>
		</Command.Root>
	</Popover.Content>
</Popover.Root>

<style>
	.combo-trigger {
		height: 38px;
		width: 100%;
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 0 12px;
		border: 1px solid var(--line);
		border-radius: var(--r-3);
		background: var(--white);
		text-align: left;
		cursor: pointer;
	}
	.combo-trigger:focus-visible {
		outline: 2px solid var(--wine);
		outline-offset: 1px;
	}
	.combo-trigger__label {
		flex: 1;
		min-width: 0;
		font-weight: 600;
		font-size: 14px;
		color: var(--ink);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.combo-trigger__placeholder {
		flex: 1;
		color: var(--slate);
		font-size: 14px;
	}
	.combo-trigger :global(.combo-trigger__chev) {
		color: var(--slate);
		flex-shrink: 0;
	}
</style>
