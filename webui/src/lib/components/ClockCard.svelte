<!-- The clock of ActaTempus: the timer, the Stempeluhr, and what still waits for
	a connection. In the sidebar, and in the small window at the tray icon
	(quick), where the page itself lists what to start. -->
<script lang="ts">
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import {
		Alert02Icon,
		CloudOffIcon,
		CloudUploadIcon,
		Login03Icon,
		Logout03Icon,
		PlayIcon,
		StopIcon
	} from '@hugeicons/core-free-icons';
	import { api } from '#lib/api.js';
	import SignIn from '#lib/components/SignIn.svelte';
	import StartForm from '#lib/components/StartForm.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import * as Popover from '#lib/components/ui/popover/index.js';
	import { theClock } from '#lib/clock.svelte.js';
	import { atClock, clock, hours, today } from '#lib/time.js';

	let { quick = false }: { quick?: boolean } = $props();

	let starting = $state(false);
	let editing = $state(false);
	let text = $state('');
	let ended = $state('');

	const now = $derived(theClock.state);
	const timer = $derived(now?.timer);
	const waiting = $derived(now ? now.waiting.length - theClock.problems.length : 0);
	const endedAt = $derived(atClock(today(), ended));

	const pad = (n: number) => String(n).padStart(2, '0');
	function digits(ms: number): string {
		const s = Math.floor(ms / 1000);
		return `${Math.floor(s / 3600)}:${pad(Math.floor(s / 60) % 60)}:${pad(s % 60)}`;
	}

	function edit(open: boolean) {
		editing = open;
		if (open) [text, ended] = [timer?.description ?? '', ''];
	}

	async function saveText() {
		if (text.trim() === timer?.description || (await theClock.run(() => api.describeTimer(text)))) editing = false;
	}

	async function stopEarlier() {
		if (endedAt !== null && (await theClock.run(() => api.stopTimer(endedAt)))) editing = false;
	}
</script>

{#snippet starter(label: string, main: boolean)}
	<Popover.Root bind:open={starting}>
		<Popover.Trigger>
			{#snippet child({ props })}
				<button {...props} type="button" class={['btn', { 'btn--main': main }]} disabled={theClock.busy}>
					{#if main}<HugeiconsIcon icon={PlayIcon} size={15} strokeWidth={2} />{/if}{label}
				</button>
			{/snippet}
		</Popover.Trigger>
		<Popover.Content side="right" align="start" class="max-h-(--bits-popover-content-available-height) w-[340px] gap-5 overflow-y-auto p-4">
			<StartForm onstarted={() => (starting = false)} />
		</Popover.Content>
	</Popover.Root>
{/snippet}

{#if now}
	<section class={['clock', { 'clock--quick': quick }]} aria-label="Uhr">
		{#if !now.connected}
			<SignIn dark why="Melde dich an, um die Uhr von hier zu steuern." />
		{:else}
			{#if timer}
				<div class="time num" title="Seit {clock(timer.start)}">
					{digits(theClock.elapsed)}{#if timer.paused}<small>pausiert</small>{/if}
				</div>
				<div class="task">
					<strong title={timer.project}>{timer.project}</strong>
					<small title={timer.description}>
						{[timer.activity, timer.description].filter(Boolean).join(' · ') || `seit ${clock(timer.start)}`}
					</small>
				</div>
				{#if now.canBook}
					<button
						type="button"
						class="btn btn--main"
						disabled={theClock.busy}
						title="Anhalten und buchen, Strg+Umschalt+U"
						onclick={() => theClock.run(() => api.stopTimer())}
					>
						<HugeiconsIcon icon={StopIcon} size={15} strokeWidth={2} />Anhalten
					</button>
					{#if !quick}
						<div class="pair">
							{@render starter('Wechseln', false)}
							<Popover.Root bind:open={() => editing, edit}>
								<Popover.Trigger>
									{#snippet child({ props })}
										<button {...props} type="button" class="btn">Ändern</button>
									{/snippet}
								</Popover.Trigger>
								<Popover.Content side="right" align="start" class="w-[320px] gap-5 p-4">
									<form
										class="form-stack"
										autocomplete="off"
										onsubmit={(e) => {
											e.preventDefault();
											saveText();
										}}
									>
										<div class="field">
											<label for="timer-text">Beschreibung</label>
											<Input id="timer-text" maxlength={2000} bind:value={text} />
										</div>
										<Button type="submit" disabled={theClock.busy}>Speichern</Button>
									</form>
									<form
										class="form-stack"
										autocomplete="off"
										onsubmit={(e) => {
											e.preventDefault();
											stopEarlier();
										}}
									>
										<div class="field">
											<label for="timer-end">Vergessen anzuhalten? Ende um</label>
											<div class="line">
												<Input id="timer-end" class="num w-[74px] text-center" placeholder="17:30" bind:value={ended} />
												<Button type="submit" variant="outline" disabled={theClock.busy || endedAt === null}>
													Bis dahin buchen
												</Button>
											</div>
										</div>
									</form>
								</Popover.Content>
							</Popover.Root>
						</div>
					{/if}
				{/if}
			{:else}
				<p class="idle">
					{#if now.elsewhere}
						In einer anderen Organisation läuft eine Uhr.
					{:else}
						Es läuft keine Uhr.
						<small>Heute <span class="num">{hours(now.bookedMs / 1000)}</span> h gebucht</small>
					{/if}
				</p>
				{#if !quick && now.canBook && !now.elsewhere}{@render starter('Uhr starten', true)}{/if}
			{/if}

			{#if now.clock}
				<div class="stamp">
					<span>
						{now.clock.in ? `Da seit ${clock(now.clock.since)}` : 'Ausgestempelt'}
						<small class="num">{hours(theClock.present / 1000)} h</small>
					</span>
					<button
						type="button"
						class="btn btn--small"
						disabled={theClock.busy}
						onclick={() => theClock.run(now.clock?.in ? api.clockOut : api.clockIn)}
					>
						<HugeiconsIcon icon={now.clock.in ? Logout03Icon : Login03Icon} size={14} strokeWidth={2} />
						{now.clock.in ? 'Gehen' : 'Kommen'}
					</button>
				</div>
				{#if now.clock.unresolved}
					<p class="hint">Gestern fehlt das Ausstempeln. Trag es in ActaTempus nach.</p>
				{/if}
			{:else if now.mode === 'clock' && !now.canClock}
				<a class="hint" href="/settings#acta">Stempeln von hier aus freischalten</a>
			{/if}

			{#if theClock.problems.length}
				<a class="hint hint--problem" href="/">
					<HugeiconsIcon icon={Alert02Icon} size={14} strokeWidth={2} />
					{theClock.problems.length === 1 ? '1 Eintrag braucht dich' : `${theClock.problems.length} Einträge brauchen dich`}
				</a>
			{/if}
			{#if now.expired}
				<SignIn dark why="Deine Anmeldung gilt nicht mehr." />
			{:else if now.error || waiting}
				<button
					type="button"
					class="hint"
					disabled={theClock.busy}
					title={now.error || 'Jetzt übertragen'}
					onclick={() => theClock.run(api.sync)}
				>
					<HugeiconsIcon icon={now.error ? CloudOffIcon : CloudUploadIcon} size={14} strokeWidth={2} />
					{[now.error && 'Ohne Verbindung', waiting && `${waiting} noch zu übertragen`].filter(Boolean).join(', ')}
				</button>
			{/if}
		{/if}
	</section>
{/if}

<style>
	.clock {
		display: flex;
		flex-direction: column;
		gap: var(--s-2);
		flex-shrink: 0;
		margin: 0 var(--s-3) var(--s-4);
		padding: var(--s-3);
		border-radius: var(--r-3);
		background: rgba(255, 255, 255, 0.1);
	}
	.clock--quick {
		margin: 0;
		padding: var(--s-4) var(--s-5);
		border-radius: 0;
		background: var(--wine) var(--grad-wine);
		color: var(--white);
	}
	.clock--quick .time {
		font-size: 34px;
	}
	.clock--quick .btn--main {
		height: 40px;
		font-size: 14px;
	}
	.time {
		display: flex;
		align-items: baseline;
		gap: 8px;
		font-size: 26px;
		font-weight: 600;
		line-height: 1.1;
	}
	.time small {
		font-family: var(--font-sans);
		font-size: 12px;
		font-weight: 400;
		color: rgba(255, 255, 255, 0.78);
	}
	.task strong,
	.task small {
		display: block;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.task strong {
		font-size: 14px;
	}
	.task small {
		font-size: 12px;
		color: rgba(255, 255, 255, 0.78);
	}
	.idle {
		margin: 0;
		font-size: 13px;
		line-height: 1.4;
		color: rgba(255, 255, 255, 0.86);
	}
	.idle small {
		display: block;
		font-size: 12px;
		color: rgba(255, 255, 255, 0.78);
	}
	.btn {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 7px;
		width: 100%;
		height: 32px;
		border: 1px solid rgba(255, 255, 255, 0.28);
		border-radius: var(--r-3);
		background: transparent;
		color: var(--white);
		font-size: 13px;
		font-weight: 600;
		text-decoration: none;
	}
	.btn:hover:not(:disabled) {
		background: rgba(255, 255, 255, 0.12);
	}
	.btn:disabled {
		opacity: 0.6;
	}
	.btn--main {
		border-color: transparent;
		background: var(--white);
		color: var(--wine-deep);
	}
	.btn--main:hover:not(:disabled) {
		background: var(--wine-tint);
	}
	.btn--small {
		width: auto;
		height: 28px;
		padding: 0 10px;
		font-size: 12px;
	}
	.pair {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: var(--s-2);
	}
	.stamp {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--s-2);
		padding-top: var(--s-2);
		border-top: 1px solid rgba(255, 255, 255, 0.16);
		font-size: 12px;
	}
	.stamp small {
		display: block;
		font-size: 12px;
		color: rgba(255, 255, 255, 0.78);
	}
	.hint {
		display: flex;
		align-items: center;
		gap: 6px;
		margin: 0;
		padding: 0;
		border: 0;
		background: transparent;
		font-size: 12px;
		text-align: left;
		color: rgba(255, 255, 255, 0.86);
	}
	.hint :global(svg) {
		flex-shrink: 0;
	}
	a.hint,
	button.hint:hover {
		text-decoration: underline;
		text-underline-offset: 2px;
	}
	.hint--problem {
		font-weight: 600;
		color: #ffd27a;
	}
</style>
