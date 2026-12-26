<script lang="ts">
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { api, message, type LogLine } from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { clockSeconds } from '#lib/time.js';

	const date = (ms: number) => new Date(ms).toLocaleDateString('de-DE', { dateStyle: 'medium' });

	let lines = $state<LogLine[]>([]);

	async function load() {
		try {
			lines = (await api.logs()).toReversed();
		} catch (e) {
			toast.error(message(e));
		}
	}

	onMount(() => {
		load();
		const timer = setInterval(load, 5000);
		return () => clearInterval(timer);
	});

	async function clear() {
		await api.clearLogs().catch((e) => toast.error(message(e)));
		load();
	}
</script>

<svelte:head><title>Protokoll – ActaTempus Desktop</title></svelte:head>

<div class="page__header">
	<div>
		<h1 class="page__title">Protokoll</h1>
		<p class="page__sub">Was das Programm getan hat, das Neueste oben</p>
	</div>
	<div class="page__actions">
		<Button variant="outline" disabled={!lines.length} onclick={clear}>Leeren</Button>
	</div>
</div>

<div class="card">
	{#if lines.length}
		<table class="tbl">
			<tbody>
				{#each lines as line, i (i)}
					<tr>
						<td class="when num">{date(line.at)} {clockSeconds(line.at)}</td>
						<td>{line.msg}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	{:else}
		<div class="empty">Das Protokoll ist leer.</div>
	{/if}
</div>

<style>
	.when {
		width: 190px;
		font-size: 12px;
		color: var(--slate);
	}
</style>
