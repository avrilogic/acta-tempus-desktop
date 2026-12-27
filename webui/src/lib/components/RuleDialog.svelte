<!-- A rule, new or changed: which windows it means and what they belong to. -->
<script lang="ts" module>
	import type { Rule } from '#lib/api.js';

	/** id 0 is a new one. */
	export type RuleDraft = Rule;

	export const newRule = (over: Partial<Rule> = {}): RuleDraft => ({
		id: 0,
		field: 'title',
		pattern: '',
		unless: '',
		first: false,
		private: false,
		projectId: '',
		project: '',
		activityId: '',
		description: '',
		...over
	});
</script>

<script lang="ts">
	import { api, message } from '#lib/api.js';
	import Choose from '#lib/components/Choose.svelte';
	import TaskFields from '#lib/components/TaskFields.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { theCatalog } from '#lib/catalog.svelte.js';

	let { draft = $bindable(), onsaved }: { draft: RuleDraft | null; onsaved: (rules: Rule[]) => void } = $props();

	let rule = $state(newRule());
	let busy = $state(false);
	let error = $state('');

	$effect(() => {
		if (!draft) return;
		rule = { ...draft };
		error = '';
		theCatalog.load();
	});

	const ready = $derived(rule.pattern.trim().length > 1 && (rule.private || rule.projectId !== ''));

	async function run(work: () => Promise<Rule[]>) {
		busy = true;
		error = '';
		try {
			const rules = await work();
			draft = null;
			onsaved(rules);
		} catch (e) {
			error = message(e);
		}
		busy = false;
	}

	const save = () =>
		run(() => {
			const project = theCatalog.list.projects.find((p) => p.id === rule.projectId)?.title ?? rule.project;
			const { id, ...rest } = { ...$state.snapshot(rule), project };
			return id ? api.changeRule(id, rest) : api.saveRule(rest);
		});
</script>

<Dialog.Root bind:open={() => draft !== null, (open) => !open && (draft = null)}>
	<Dialog.Content class="max-h-[calc(100dvh-32px)] overflow-y-auto p-6 sm:max-w-md">
		{#if draft}
			<Dialog.Header>
				<Dialog.Title class="text-base font-bold">{rule.id ? 'Regel ändern' : 'Neue Regel'}</Dialog.Title>
				<Dialog.Description class="text-sm">Fenster, die passen, gehören ab jetzt immer dorthin.</Dialog.Description>
			</Dialog.Header>
			<form
				class="form-stack"
				autocomplete="off"
				onsubmit={(e) => {
					e.preventDefault();
					save();
				}}
			>
				<div class="field">
					<label for="rule-pattern">Fenster</label>
					<div class="row">
						<Choose
							class="w-[140px]"
							aria-label="Wo gesucht wird"
							options={[
								['title', 'Fenstertitel'],
								['process', 'Programm']
							]}
							bind:value={() => rule.field, (v) => (rule.field = v as Rule['field'])}
						/>
						<Input id="rule-pattern" class="flex-1" placeholder="enthält …" maxlength={200} bind:value={rule.pattern} />
					</div>
				</div>
				<div class="field">
					<label for="rule-unless">Außer der Titel enthält (freiwillig)</label>
					<Input id="rule-unless" maxlength={200} bind:value={rule.unless} />
				</div>
				<div class="field">
					<label for="rule-target">Gehört zu</label>
					<Choose
						id="rule-target"
						class="w-full"
						options={[
							['project', 'Einem Projekt'],
							['private', 'Privat, nicht buchen']
						]}
						bind:value={() => (rule.private ? 'private' : 'project'), (v) => (rule.private = v === 'private')}
					/>
					{#if rule.private}
						<p class="field-hint">Diese Zeit steht nicht bei „Noch offen“, und kein Agent erfährt davon.</p>
					{/if}
				</div>
				{#if !rule.private}
					<TaskFields
						id="rule"
						fallback={rule.project}
						bind:projectId={rule.projectId}
						bind:activityId={rule.activityId}
						bind:description={rule.description}
					/>
				{/if}
				<div class="first">
					<label for="rule-first">
						Hat Vorrang
						<small>Sonst zählt ein Fenstertitel vor einem Programm und ein längerer Suchtext vor einem kürzeren.</small>
					</label>
					<Switch id="rule-first" bind:checked={rule.first} />
				</div>
				{#if error}<div class="alert alert--danger">{error}</div>{/if}
				<div class="form-actions">
					<Button type="submit" disabled={busy || !ready}>{rule.id ? 'Speichern' : 'Anlegen'}</Button>
					{#if rule.id}
						<Button variant="outline" disabled={busy} onclick={() => run(() => api.deleteRule(rule.id))}>Löschen</Button>
					{/if}
				</div>
			</form>
		{/if}
	</Dialog.Content>
</Dialog.Root>

<style>
	.row {
		display: flex;
		gap: var(--s-2);
	}
	.first {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--s-4);
	}
	.first label {
		font-size: 14px;
		font-weight: 600;
	}
	.first small {
		display: block;
		font-size: 12px;
		font-weight: 400;
		line-height: 1.45;
		color: var(--slate);
	}
</style>
