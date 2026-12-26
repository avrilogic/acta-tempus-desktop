<!-- Starts the clock: what one did lately with one click, or something else.
	folded: the fields for something else come only when asked for. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import { PlayIcon } from '@hugeicons/core-free-icons';
	import { api, type Chosen } from '#lib/api.js';
	import TaskFields from '#lib/components/TaskFields.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { theCatalog } from '#lib/catalog.svelte.js';
	import { theClock } from '#lib/clock.svelte.js';
	import { atClock, clock, today } from '#lib/time.js';

	let { onstarted, folded = false }: { onstarted?: () => void; folded?: boolean } = $props();

	let other = $state(false);

	let projectId = $state('');
	let activityId = $state('');
	let description = $state('');
	let since = $state('');

	const clockState = $derived(theClock.state);
	const running = $derived(clockState?.timer);
	const recent = $derived(
		clockState?.recent.filter(
			(t) => !running || t.projectId !== running.projectId || t.activityId !== running.activityId
		) ?? []
	);
	/** Going on where the last entry ends leaves no hole in the day. */
	const lastEnd = $derived(!running && clockState && theClock.now - clockState.lastEnd < 3 * 3_600_000 ? clockState.lastEnd : 0);
	const listed = $derived(recent.length > 0 && !(folded && other));
	const at = $derived(since.trim() === '' ? 0 : atClock(today(), since));

	onMount(() => {
		theCatalog.load();
	});

	async function start(task: Chosen) {
		if (at === null) return;
		if (await theClock.run(() => api.startTimer(task, at))) {
			other = false;
			[projectId, activityId, description, since] = ['', '', '', ''];
			onstarted?.();
		}
	}
</script>

{#if listed}
	<div>
		<h3 class="title">{running ? 'Wechseln zu' : 'Zuletzt'}</h3>
		<ul class="recent">
			{#each recent as task (task.projectId + task.activityId)}
				<li>
					<button type="button" disabled={theClock.busy || at === null} onclick={() => start(task)}>
						<HugeiconsIcon icon={PlayIcon} size={14} strokeWidth={2} />
						<span>
							<b>{task.project}</b>
							{#if task.activity || task.description}
								<small>{[task.activity, task.description].filter(Boolean).join(' · ')}</small>
							{/if}
						</span>
					</button>
				</li>
			{/each}
		</ul>
	</div>
{/if}
{#if folded && listed}
	<Button variant="outline" onclick={() => (other = true)}>Etwas anderes …</Button>
{:else}
	<form
		class="form-stack"
		autocomplete="off"
		onsubmit={(e) => {
			e.preventDefault();
			start({ projectId, activityId, description });
		}}
	>
		{#if recent.length}
			<div class="title-line">
				<h3 class="title">Etwas anderes</h3>
				{#if folded}<Button variant="link" size="sm" onclick={() => (other = false)}>Zurück</Button>{/if}
			</div>
		{/if}
		<TaskFields id="start" bind:projectId bind:activityId bind:description />
		<div class="since">
			<label for="start-since">Beginn</label>
			<Input id="start-since" class="num w-[74px] shrink-0 text-center" placeholder="jetzt" bind:value={since} />
			{#if lastEnd}
				<Button variant="link" size="sm" onclick={() => (since = clock(lastEnd))}>
					ab letztem Ende, {clock(lastEnd)}
				</Button>
			{/if}
		</div>
		{#if at === null}<p class="problem">Uhrzeit bitte als 09:30 eingeben.</p>{/if}
		<Button type="submit" disabled={theClock.busy || !projectId || at === null}>
			<HugeiconsIcon icon={PlayIcon} strokeWidth={2} />{running ? 'Wechseln' : 'Uhr starten'}
		</Button>
	</form>
{/if}

<style>
	.title {
		margin: 0;
		font-size: 12px;
		font-weight: 700;
		color: var(--slate);
	}
	.title-line {
		display: flex;
		align-items: center;
		justify-content: space-between;
	}
	.recent {
		margin: 6px -4px 0;
		padding: 0;
		list-style: none;
	}
	.recent button {
		display: flex;
		align-items: center;
		gap: 10px;
		width: 100%;
		padding: 7px 8px;
		border: 0;
		border-radius: var(--r-2);
		background: transparent;
		color: var(--wine);
		text-align: left;
	}
	.recent button:hover:not(:disabled) {
		background: var(--wine-tint);
	}
	.recent span {
		min-width: 0;
		color: var(--ink);
		font-size: 13px;
	}
	.recent b,
	.recent small {
		display: block;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.recent small {
		font-size: 12px;
		color: var(--slate);
	}
	.since {
		display: flex;
		align-items: center;
		gap: var(--s-2);
		font-size: 13px;
	}
	.problem {
		margin: 0;
		font-size: 12px;
		color: var(--danger);
	}
</style>
