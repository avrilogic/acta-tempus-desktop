<!-- Which window belongs to which project. -->
<script lang="ts">
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import { Delete02Icon } from '@hugeicons/core-free-icons';
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { api, message, type Catalog, type Rule } from '#lib/api.js';
	import Choose from '#lib/components/Choose.svelte';
	import ProjectCombobox from '#lib/components/ProjectCombobox.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';

	let { catalog }: { catalog: Catalog } = $props();

	let rules = $state<Rule[] | null>(null);
	let field = $state<Rule['field']>('title');
	let pattern = $state('');
	let projectId = $state('');

	async function run(work: Promise<Rule[]>) {
		try {
			rules = await work;
			return true;
		} catch (e) {
			toast.error(message(e));
			return false;
		}
	}
	onMount(() => {
		run(api.rules());
	});

	async function add() {
		const project = catalog.projects.find((p) => p.id === projectId)?.title ?? '';
		if (await run(api.saveRule({ field, pattern, projectId, project, activityId: '', description: '' })))
			pattern = '';
	}
</script>

{#each rules ?? [] as rule (rule.id)}
	<div class="option">
		<div class="option__text">
			{rule.project}
			<small>{rule.field === 'title' ? 'Fenstertitel' : 'Programm'} enthält „{rule.pattern}“</small>
		</div>
		<Button
			variant="outline"
			size="icon-sm"
			aria-label="Regel „{rule.pattern}“ löschen"
			onclick={() => run(api.deleteRule(rule.id))}
		>
			<HugeiconsIcon icon={Delete02Icon} strokeWidth={2} />
		</Button>
	</div>
{/each}
{#if rules?.length === 0}
	<p class="field-hint">Noch keine Regel. Beim Buchen kannst du dir eine merken lassen.</p>
{/if}
{#if catalog.projects.length}
	<form
		class="new"
		onsubmit={(e) => {
			e.preventDefault();
			add();
		}}
	>
		<Choose
			aria-label="Wo gesucht wird"
			options={[
				['title', 'Fenstertitel'],
				['process', 'Programm']
			]}
			bind:value={() => field, (v) => (field = v as Rule['field'])}
		/>
		<Input placeholder="enthält …" aria-label="Suchtext" bind:value={pattern} />
		<ProjectCombobox projects={catalog.projects} bind:value={projectId} />
		<Button type="submit" variant="outline" disabled={pattern.trim().length < 2 || !projectId}>Anlegen</Button>
	</form>
{/if}

<style>
	.new {
		display: grid;
		grid-template-columns: 140px 1fr 1.3fr auto;
		gap: var(--s-2);
		margin-top: var(--s-4);
	}
</style>
