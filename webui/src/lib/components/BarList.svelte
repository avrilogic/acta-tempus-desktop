<!-- Times by name, the longest first; every bar carries its name and value. -->
<script lang="ts">
	import type { Sum } from '#lib/api.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { hours } from '#lib/time.js';

	let { items, total }: { items: Sum[]; total: number } = $props();

	const short = 10;
	let all = $state(false);
	const shown = $derived(all ? items : items.slice(0, short));
	const most = $derived(Math.max(1, ...items.map((i) => i.seconds)));
</script>

<ul>
	{#each shown as item (item.name)}
		<li>
			<span class="name" title={item.name}>{item.name}</span>
			<span class="track"><span style="width:{(item.seconds / most) * 100}%"></span></span>
			<span class="num">{hours(item.seconds)}</span>
			<span class="share">{total ? Math.round((item.seconds / total) * 100) : 0} %</span>
		</li>
	{/each}
</ul>
{#if items.length > short}
	<Button variant="link" onclick={() => (all = !all)}>
		{all ? 'Weniger zeigen' : `Alle ${items.length} zeigen`}
	</Button>
{/if}

<style>
	ul {
		display: grid;
		grid-template-columns: minmax(90px, 160px) 1fr auto auto;
		gap: 10px 12px;
		align-items: center;
		margin: 0;
		padding: 0;
		list-style: none;
		font-size: 13px;
	}
	li {
		display: contents;
	}
	.name {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		font-weight: 600;
	}
	.track span {
		display: block;
		height: 12px;
		min-width: 2px;
		border-radius: 0 4px 4px 0;
		background: var(--wine);
	}
	.num,
	.share {
		text-align: right;
	}
	.share {
		color: var(--slate);
	}
</style>
