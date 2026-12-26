<!-- What one works on: project, activity and a text. -->
<script lang="ts">
	import Choose from '#lib/components/Choose.svelte';
	import ProjectCombobox from '#lib/components/ProjectCombobox.svelte';
	import { Input } from '#lib/components/ui/input/index.js';
	import { theCatalog } from '#lib/catalog.svelte.js';

	let {
		projectId = $bindable(''),
		activityId = $bindable(''),
		description = $bindable(''),
		fallback = '',
		id
	}: {
		projectId?: string;
		activityId?: string;
		description?: string;
		/** Name of the project while the list is not there. */
		fallback?: string;
		/** Begins the ids of the fields. */
		id: string;
	} = $props();

	const { projects, activities } = $derived(theCatalog.list);
</script>

<div class="field">
	<label for="{id}-project">Projekt</label>
	<ProjectCombobox id="{id}-project" {projects} {fallback} bind:value={projectId} />
</div>
{#if activities.length}
	<div class="field">
		<label for="{id}-activity">Tätigkeit</label>
		<Choose
			id="{id}-activity"
			class="w-full"
			options={[['', 'Ohne Tätigkeit'], ...activities.map((a) => [a.id, a.name] as const)]}
			bind:value={activityId}
		/>
	</div>
{/if}
<div class="field">
	<label for="{id}-text">Beschreibung</label>
	<Input id="{id}-text" maxlength={2000} bind:value={description} />
</div>
