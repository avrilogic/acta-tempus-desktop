<!-- A booking by hand, or the correction of one that ActaTempus did not take. -->
<script lang="ts" module>
	import type { Task } from '#lib/api.js';

	export type Draft = {
		day: string;
		start: number;
		end: number;
		/** The end of the day reads 24:00. */
		dayEnd: number;
		task?: Task;
		/** The number of the booking that waits, or none for a new one. */
		waiting?: number;
		problem?: string;
	};
</script>

<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { api, ApiError, message } from '#lib/api.js';
	import TaskFields from '#lib/components/TaskFields.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { theCatalog } from '#lib/catalog.svelte.js';
	import { theClock } from '#lib/clock.svelte.js';
	import { atClock, dayLabel, endClock, hours } from '#lib/time.js';

	let { draft = $bindable(), onsaved }: { draft: Draft | null; onsaved: () => void } = $props();

	let from = $state('');
	let to = $state('');
	let projectId = $state('');
	let activityId = $state('');
	let description = $state('');
	let busy = $state(false);
	/** The same until the booking is answered: a second try books once. */
	let requestId = '';

	$effect(() => {
		if (!draft) return;
		[from, to] = [endClock(draft.start, draft.dayEnd), endClock(draft.end, draft.dayEnd)];
		projectId = draft.task?.projectId ?? '';
		activityId = draft.task?.activityId ?? '';
		description = draft.task?.description ?? '';
		requestId = crypto.randomUUID();
		theCatalog.load();
	});

	const start = $derived(draft && atClock(draft.day, from));
	const end = $derived(draft && atClock(draft.day, to));
	const seconds = $derived(start !== null && end !== null ? (end - start) / 1000 : 0);
	const problem = $derived(
		start === null || end === null
			? 'Uhrzeit bitte als 09:30 eingeben.'
			: seconds < 60
				? 'Das Ende liegt nicht nach dem Anfang.'
				: ''
	);

	async function save() {
		if (!draft || start === null || end === null) return;
		const entry = { start, end, projectId, activityId, description: description.trim() };
		if (draft.waiting) {
			const id = draft.waiting;
			if (await theClock.run(() => api.correct(id, entry))) done();
			return;
		}
		busy = true;
		try {
			const { id } = await api.book({ ...entry, requestId, pictures: false });
			if (id) toast.success('Gebucht');
			else toast.success('Gemerkt', { description: 'Die Buchung geht an ActaTempus, sobald es erreichbar ist.' });
			theClock.refresh();
			done();
		} catch (e) {
			if (e instanceof ApiError && e.refused) requestId = crypto.randomUUID();
			toast.error(message(e));
		}
		busy = false;
	}

	async function discard() {
		const id = draft?.waiting;
		if (id && (await theClock.run(() => api.discard(id)))) done();
	}

	function done() {
		draft = null;
		onsaved();
	}
</script>

<Dialog.Root bind:open={() => draft !== null, (open) => !open && (draft = null)}>
	<Dialog.Content class="p-6 sm:max-w-md">
		{#if draft}
			<Dialog.Header>
				<Dialog.Title class="text-base font-bold">
					{draft.waiting ? 'Buchung ändern' : 'Neue Buchung'}
				</Dialog.Title>
				<Dialog.Description class="text-sm">
					{dayLabel(draft.day)}{draft.waiting && !draft.problem ? ', noch nicht übertragen' : ''}
				</Dialog.Description>
			</Dialog.Header>
			<form
				class="form-stack"
				autocomplete="off"
				onsubmit={(e) => {
					e.preventDefault();
					save();
				}}
			>
				{#if draft.problem}<div class="alert alert--danger">{draft.problem}</div>{/if}
				<div class="line">
					<Input class="w-[74px] text-center num" aria-label="Von" bind:value={from} />
					<span>–</span>
					<Input class="w-[74px] text-center num" aria-label="Bis" bind:value={to} />
					<span class="num duration">{hours(Math.max(0, seconds))} h</span>
				</div>
				{#if problem}<p class="problem">{problem}</p>{/if}
				<TaskFields id="entry" fallback={draft.task?.project} bind:projectId bind:activityId bind:description />
				<div class="form-actions">
					<Button type="submit" disabled={busy || theClock.busy || !projectId || problem !== ''}>
						{draft.waiting ? 'Speichern und übertragen' : 'Buchen'}
					</Button>
					{#if draft.waiting}
						<Button variant="outline" disabled={theClock.busy} onclick={discard}>Verwerfen</Button>
					{/if}
				</div>
			</form>
		{/if}
	</Dialog.Content>
</Dialog.Root>

<style>
	.duration {
		margin-left: auto;
		font-size: 14px;
		font-weight: 600;
	}
	.problem {
		margin: 0;
		font-size: 12px;
		color: var(--danger);
	}
</style>
