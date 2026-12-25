<!-- One day back or forward, a date, and today. -->
<script lang="ts">
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import { ArrowLeft01Icon, ArrowRight01Icon } from '@hugeicons/core-free-icons';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { addDays, isDay, today } from '#lib/time.js';

	let { day, onchange }: { day: string; onchange: (day: string) => void } = $props();
</script>

<Button variant="outline" size="icon" aria-label="Tag zurück" onclick={() => onchange(addDays(day, -1))}>
	<HugeiconsIcon icon={ArrowLeft01Icon} strokeWidth={2} />
</Button>
<Input
	type="date"
	class="w-[150px]"
	aria-label="Tag"
	value={day}
	max={today()}
	onchange={(e) => {
		const picked = e.currentTarget.value;
		if (isDay(picked)) onchange(picked);
	}}
/>
<Button
	variant="outline"
	size="icon"
	aria-label="Tag vor"
	disabled={day >= today()}
	onclick={() => onchange(addDays(day, 1))}
>
	<HugeiconsIcon icon={ArrowRight01Icon} strokeWidth={2} />
</Button>
<Button variant="outline" disabled={day === today()} onclick={() => onchange(today())}>Heute</Button>
