<!-- One stretch of work that is not booked yet: check, choose a project, book. -->
<script lang="ts">
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import { Image02Icon, ViewOffSlashIcon } from '@hugeicons/core-free-icons';
	import { toast } from 'svelte-sonner';
	import { api, ApiError, message, type Block, type Catalog, type Day, type Pin } from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import Choose from '#lib/components/Choose.svelte';
	import PinStrip from '#lib/components/PinStrip.svelte';
	import ProgramIcon from '#lib/components/ProgramIcon.svelte';
	import ProjectCombobox from '#lib/components/ProjectCombobox.svelte';
	import { newRule, type RuleDraft } from '#lib/components/RuleDialog.svelte';
	import { upload, waiting } from '#lib/pins.js';
	import { atClock, endClock, hours } from '#lib/time.js';

	let {
		block,
		day,
		catalog,
		pins,
		onbooked,
		onhide,
		onunpin,
		onrule
	}: {
		block: Block;
		day: Day;
		catalog: Catalog;
		/** All kept pictures of the day. */
		pins: Pin[];
		onbooked: () => void;
		onhide: () => void;
		onunpin: (pin: Pin) => void;
		onrule: (draft: RuleDraft) => void;
	} = $props();

	// What the person typed wins; until then the block may still grow.
	let typedStart = $state<string | null>(null);
	let typedEnd = $state<string | null>(null);
	let pickedProject = $state<string | null>(null);
	let pickedActivity = $state<string | null>(null);
	let typedText = $state<string | null>(null);
	let ticked = $state<boolean | null>(null);
	let busy = $state(false);
	/** Stays the same until the booking is answered, so a retry after a lost
	 * answer cannot book twice. */
	let requestId = crypto.randomUUID();

	const start = $derived(typedStart ?? endClock(block.start, day.end));
	const end = $derived(typedEnd ?? endClock(block.end, day.end));
	/** Only what earlier bookings make sure of is filled in. */
	const sure = $derived(block.suggestion?.sure === 'high' ? block.suggestion : null);
	const projectId = $derived(pickedProject ?? (block.projectId || (sure?.projectId ?? '')));
	const activityId = $derived(
		pickedActivity ?? (block.activityId || (sure?.projectId === projectId ? sure.activityId : ''))
	);
	/** Of no use any more once the person chose something else. */
	const guess = $derived(
		pickedProject === null || pickedProject === block.suggestion?.projectId ? block.suggestion : null
	);
	const text = $derived(typedText ?? block.description);
	const from = $derived(atClock(day.day, start));
	const to = $derived(atClock(day.day, end));
	const seconds = $derived(from !== null && to !== null ? (to - from) / 1000 : 0);
	/** They follow the times the person sets. */
	const kept = $derived(waiting(pins, { start: from ?? block.start, end: to ?? block.end }));
	const canRemember = $derived(block.pattern !== '' && block.ruleId === 0 && projectId !== '');
	/** What is sure by itself needs no rule. */
	const remember = $derived(ticked ?? !sure);
	const problem = $derived(
		from === null || to === null
			? 'Uhrzeit bitte als 09:30 eingeben.'
			: seconds < 60
				? 'Das Ende liegt nicht nach dem Anfang.'
				: ''
	);

	function take() {
		pickedProject = block.suggestion?.projectId ?? null;
		pickedActivity = block.suggestion?.activityId ?? null;
	}

	async function rule() {
		if (block.ruleId) {
			const known = await api.rules().catch(() => []);
			const mine = known.find((r) => r.id === block.ruleId);
			if (mine) onrule(mine);
			return;
		}
		const project = catalog.projects.find((p) => p.id === projectId)?.title ?? '';
		onrule(newRule({ pattern: block.pattern || (block.parts[0]?.title ?? ''), projectId, project, activityId }));
	}

	/** Books what the card shows and says whether that worked. Of several at once
	 * only the page speaks. */
	export async function book(several = false): Promise<boolean> {
		if (busy || from === null || to === null || problem || !projectId) return false;
		busy = true;
		const pictures = kept;
		let entry;
		try {
			entry = await api.book({
				requestId,
				start: from,
				end: to,
				projectId,
				activityId,
				description: text,
				pictures: pictures.length > 0
			});
		} catch (e) {
			if (e instanceof ApiError && e.refused) requestId = crypto.randomUUID();
			toast.error(message(e));
			busy = false;
			return false;
		}
		if (canRemember && remember) {
			const project = catalog.projects.find((p) => p.id === projectId)?.title ?? '';
			await api
				.saveRule(newRule({ pattern: block.pattern, projectId, project, activityId }))
				.catch((e) => toast.error(message(e)));
		}
		if (entry.id) {
			if (!several) toast.success('Gebucht');
			await upload(pictures, entry.id);
		} else if (!several) {
			// The pictures follow with the entry.
			toast.success('Gemerkt', { description: 'Die Buchung geht an ActaTempus, sobald es erreichbar ist.' });
		}
		busy = false;
		if (!several) onbooked();
		return true;
	}
</script>

<article class="block card">
	<header class="block__hd">
		<div class="block__time">
			<Input class="w-[74px] text-center num" aria-label="Von" bind:value={() => start, (v) => (typedStart = v)} />
			<span>–</span>
			<Input class="w-[74px] text-center num" aria-label="Bis" bind:value={() => end, (v) => (typedEnd = v)} />
		</div>
		<h3 class="block__topic" title={block.topic}>{block.topic}</h3>
		<span class="block__dur num">{hours(seconds)} h</span>
		<Button
			variant="outline"
			size="icon-sm"
			aria-label="Bilder ansehen"
			title="Bilder dieser Zeit ansehen und welche für die Buchung merken"
			href="/gallery?at={block.start}"
		>
			<HugeiconsIcon icon={Image02Icon} strokeWidth={2} />
		</Button>
		<Button variant="outline" size="icon-sm" aria-label="Ausblenden" title="Ausblenden, nicht buchen" onclick={onhide}>
			<HugeiconsIcon icon={ViewOffSlashIcon} strokeWidth={2} />
		</Button>
	</header>
	{#if problem}<p class="block__problem">{problem}</p>{/if}

	<ul class="block__parts">
		{#each block.parts.slice(0, 3) as part, i (i)}
			<li>
				<span class="num">{hours(part.seconds)}</span>
				<ProgramIcon name={part.program} size={16} />
				<span class="truncate" title={part.title}><b>{part.program}</b> {part.title}</span>
			</li>
		{/each}
	</ul>
	{#if kept.length}<PinStrip pins={kept} onremove={onunpin} />{/if}

	{#if day.connected}
		<div class="block__why">
			{#if block.ruleText}
				<span class="badge badge--grey">Regel</span>
				<span class="text">{block.ruleText}</span>
			{:else if guess?.sure === 'high'}
				<span class="badge badge--green">Vorschlag</span>
				<span class="text">{guess.reasons.join(', ')}</span>
			{:else if guess?.sure === 'maybe'}
				<span class="badge badge--gold">Vielleicht</span>
				<span class="text">
					<b>{guess.project}{guess.activity ? `, ${guess.activity}` : ''}</b>: {guess.reasons.join(', ')}
				</span>
				{#if pickedProject === null}<Button variant="link" onclick={take}>Übernehmen</Button>{/if}
			{:else if guess}
				<span class="badge badge--grey">Unklar</span>
				<span class="text">Keine frühere Buchung passt dazu.</span>
			{/if}
			<Button variant="link" class="ml-auto" onclick={rule}>
				{block.ruleId ? 'Regel ändern' : 'Regel anlegen'}
			</Button>
		</div>
		<div class={['block__form', !catalog.activities.length && 'block__form--short']}>
			<ProjectCombobox
				projects={catalog.projects}
				fallback={block.project}
				bind:value={() => projectId, (v) => (pickedProject = v)}
			/>
			{#if catalog.activities.length}
				<Choose
					aria-label="Tätigkeit"
					options={[['', 'Ohne Tätigkeit'], ...catalog.activities.map((a) => [a.id, a.name] as const)]}
					bind:value={() => activityId, (v) => (pickedActivity = v)}
				/>
			{/if}
			<Input
				placeholder="Beschreibung"
				aria-label="Beschreibung"
				maxlength={2000}
				bind:value={() => text, (v) => (typedText = v)}
			/>
			<Button disabled={busy || !projectId || problem !== '' || !day.writable} onclick={() => book()}>
				{busy ? 'Bucht …' : 'Buchen'}
			</Button>
		</div>
		{#if canRemember}
			<label class="block__remember">
				<input type="checkbox" bind:checked={() => remember, (v) => (ticked = v)} />
				„{block.pattern}“ beim nächsten Mal diesem Projekt zuordnen
			</label>
		{/if}
	{/if}
</article>

<style>
	.block {
		padding: var(--s-4) var(--s-5);
	}
	.block__hd {
		display: flex;
		align-items: center;
		gap: var(--s-4);
	}
	.block__time {
		display: flex;
		align-items: center;
		gap: 6px;
		color: var(--slate);
	}
	.block__topic {
		flex: 1;
		min-width: 0;
		margin: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		font-size: 15px;
		font-weight: 700;
	}
	.block__dur {
		font-size: 14px;
		font-weight: 600;
	}
	.block__problem {
		margin: 6px 0 0;
		font-size: 12px;
		color: var(--danger);
	}
	.block__parts {
		margin: var(--s-3) 0 0;
		padding: 0;
		list-style: none;
		font-size: 12px;
		color: var(--slate);
	}
	.block__parts li {
		display: flex;
		align-items: center;
		gap: 10px;
		line-height: 1.9;
	}
	.block__why {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 4px 10px;
		margin-top: var(--s-3);
		font-size: 12px;
		line-height: 1.45;
		color: var(--slate);
	}
	.text {
		flex: 1 1 240px;
		min-width: 0;
	}
	.block__why b {
		color: var(--ink);
	}
	.block__why :global([data-slot='button']) {
		height: auto;
		padding: 0;
		font-size: 12px;
	}
	.block__form {
		display: grid;
		grid-template-columns: minmax(180px, 1.2fr) minmax(130px, 0.7fr) 2fr auto;
		gap: var(--s-2);
		margin-top: var(--s-3);
	}
	.block__form--short {
		grid-template-columns: minmax(180px, 1.2fr) 2fr auto;
	}
	.block__remember {
		display: inline-flex;
		align-items: center;
		gap: 8px;
		margin-top: var(--s-3);
		font-size: 12px;
		color: var(--slate);
		cursor: pointer;
	}
	.block__remember input {
		accent-color: var(--wine);
	}
</style>
