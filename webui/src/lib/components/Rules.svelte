<!-- Which window belongs to which project. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { api, message, type Rule } from '#lib/api.js';
	import RuleDialog, { newRule, type RuleDraft } from '#lib/components/RuleDialog.svelte';
	import { Button } from '#lib/components/ui/button/index.js';

	let rules = $state<Rule[] | null>(null);
	let draft = $state<RuleDraft | null>(null);

	onMount(async () => {
		try {
			rules = await api.rules();
		} catch (e) {
			toast.error(message(e));
		}
	});

	const about = (rule: Rule) =>
		`${rule.field === 'title' ? 'Fenstertitel' : 'Programm'} enthält „${rule.pattern}“` +
		(rule.unless ? `, außer mit „${rule.unless}“` : '') +
		(rule.first ? ', hat Vorrang' : '');
</script>

<p class="field-hint">
	Ohne Regel schlägt das Programm ein Projekt vor, wenn frühere Buchungen passen. Eine Regel legt es fest.
</p>
{#each rules ?? [] as rule (rule.id)}
	<div class="option">
		<div class="option__text">
			{rule.private ? 'Privat, nicht buchen' : rule.project}
			<small>{about(rule)}</small>
		</div>
		<Button variant="outline" size="sm" aria-label="Regel „{rule.pattern}“ ändern" onclick={() => (draft = rule)}>
			Ändern
		</Button>
	</div>
{/each}
{#if rules}
	<div class="form-actions">
		<Button variant="outline" onclick={() => (draft = newRule())}>Regel anlegen</Button>
	</div>
{/if}

<RuleDialog bind:draft onsaved={(next) => (rules = next)} />
