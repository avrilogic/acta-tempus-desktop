<script lang="ts">
	import '../app.css';
	import { onMount } from 'svelte';
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import {
		Calendar03Icon,
		ChartHistogramIcon,
		CheckListIcon,
		Delete02Icon,
		Image02Icon,
		PauseIcon,
		PlayIcon,
		Settings01Icon,
		TextAlignLeftIcon
	} from '@hugeicons/core-free-icons';
	import { toast } from 'svelte-sonner';
	import { Toaster } from '#lib/components/ui/sonner/index.js';
	import type { ClockState, Recorder } from '#lib/api.js';
	import ClockCard from '#lib/components/ClockCard.svelte';
	import TitleBar from '#lib/components/TitleBar.svelte';
	import { theClock } from '#lib/clock.svelte.js';
	import { inProgram, runtime } from '#lib/program.js';
	import { programs } from '#lib/programs.svelte.js';
	import { live, modeText } from '#lib/status.svelte.js';
	import { count } from '#lib/time.js';

	let { children } = $props();

	const items = [
		{ href: '/', label: 'Mein Tag', icon: CheckListIcon },
		{ href: '/calendar', label: 'Kalender', icon: Calendar03Icon },
		{ href: '/gallery', label: 'Galerie', icon: Image02Icon },
		{ href: '/stats', label: 'Statistik', icon: ChartHistogramIcon }
	] as const;
	const more = [
		{ href: '/settings', label: 'Einstellungen', icon: Settings01Icon },
		{ href: '/cleanup', label: 'Aufräumen', icon: Delete02Icon },
		{ href: '/logs', label: 'Protokoll', icon: TextAlignLeftIcon }
	] as const;

	/** Pages that use the whole window and scroll inside. */
	const fills = ['/gallery', '/calendar'];

	const recorder = $derived(live.status?.recorder);
	/** The small window at the tray icon has nothing around its page. */
	const quick = $derived(page.url.pathname === '/quick');
	const paused = $derived(recorder?.mode === 'paused');

	// New programs get their icon and color while the window is open.
	afterNavigate(() => void programs.load());

	onMount(() => {
		const refresh = () => {
			live.refresh();
			theClock.refresh();
		};
		refresh();
		const timer = setInterval(refresh, 5000);
		const second = setInterval(() => (theClock.now = Date.now()), 1000);
		// The clock of a hidden page stands still.
		const shown = () => {
			if (document.visibilityState === 'visible') refresh();
		};
		document.addEventListener('visibilitychange', shown);
		let stop = () => {};
		// Only inside the program: the tray opens pages and reports changes.
		if (inProgram) {
			runtime().then(({ Events }) => {
				const offs = [
					Events.On('navigate', (e: { data: string }) => {
						if (!quick) goto(e.data as '/');
					}),
					Events.On('status', (e: { data: Recorder }) => live.show(e.data)),
					Events.On('clock', (e: { data: ClockState }) => theClock.show(e.data)),
					Events.On('problem', (e: { data: string }) => {
						if (!quick) toast.error(e.data);
					})
				];
				stop = () => offs.forEach((off) => off());
			});
		}
		return () => {
			clearInterval(timer);
			clearInterval(second);
			document.removeEventListener('visibilitychange', shown);
			stop();
		};
	});

</script>

{#snippet link(item: (typeof items)[number] | (typeof more)[number])}
	<a
		class={['nav__item', { active: page.url.pathname === item.href }]}
		aria-current={page.url.pathname === item.href ? 'page' : undefined}
		href={item.href}
	>
		<HugeiconsIcon icon={item.icon} class="nav__item-icon" strokeWidth={2} />
		{item.label}
	</a>
{/snippet}

<Toaster position={quick ? 'top-center' : 'bottom-right'} />

{#if quick}
	{@render children()}
{:else}
	<div class={['app', 'app--no-topbar', { 'app--titled': inProgram }]}>
		<aside class="sidebar">
			<div class={['sidebar__brand', { 'window-drag': inProgram }]}>
				<img class="sidebar__mark mark" src="/favicon.svg" alt="" />
				<div class="product">
					<span class="name">ActaTempus</span>
					<span class="sub">Desktop</span>
				</div>
			</div>
			<ClockCard />
			<nav class="nav pages" aria-label="Seiten">
				{#each items as item (item.href)}{@render link(item)}{/each}
				<div class="nav__section">Programm</div>
				{#each more as item (item.href)}{@render link(item)}{/each}
			</nav>

			<div class="recorder">
				{#if recorder}
					<div class="recorder__state">
						<span class="recorder__dot recorder__dot--{recorder.mode}"></span>
						<div>
							<strong>{modeText[recorder.mode]}</strong>
							<small title={recorder.error}>
								{recorder.error ?? `${count(recorder.session)} ${recorder.session === 1 ? 'Bild' : 'Bilder'} seit dem Start`}
							</small>
						</div>
					</div>
					<button type="button" class="recorder__btn" onclick={() => live.togglePause()} title="Strg+Umschalt+R">
						<HugeiconsIcon icon={paused ? PlayIcon : PauseIcon} size={15} strokeWidth={2} />
						{paused ? 'Fortsetzen' : 'Pausieren'}
					</button>
				{/if}
			</div>
		</aside>
		{#if inProgram}<div class="title"><TitleBar /></div>{/if}
		<main class={['main', { 'main--fill': fills.includes(page.url.pathname) }]}>
			<div class="page">{@render children()}</div>
		</main>
	</div>
{/if}

<style>
	/* Inside the program the pages draw the title bar; the sidebar goes up to the
	   edge of the window. */
	.app--titled {
		grid-template-rows: auto minmax(0, 1fr);
		grid-template-areas:
			'sidebar title'
			'sidebar main';
	}
	.title {
		grid-area: title;
		min-width: 0;
	}
	.app--titled .main {
		padding-top: var(--s-3);
	}
	.mark {
		width: 36px;
		height: 36px;
	}
	.sidebar__brand {
		flex-shrink: 0;
		padding-bottom: var(--s-4);
		margin-bottom: var(--s-4);
	}
	/* In a low window the pages scroll, clock and recorder stay. */
	.pages {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
		scrollbar-width: thin;
		scrollbar-color: rgba(255, 255, 255, 0.3) transparent;
	}
	.pages .nav__item {
		padding-block: 7px;
	}
	.recorder {
		flex-shrink: 0;
		margin: var(--s-3) var(--s-3) 0;
		padding: var(--s-3);
		border-radius: var(--r-3);
		background: rgba(255, 255, 255, 0.08);
	}
	.recorder__state {
		display: flex;
		align-items: baseline;
		gap: 10px;
		min-width: 0;
	}
	.recorder__state strong {
		display: block;
		font-size: 13px;
	}
	.recorder__state small {
		display: block;
		max-width: 160px;
		overflow: hidden;
		text-overflow: ellipsis;
		font-size: 12px;
		color: rgba(255, 255, 255, 0.72);
	}
	.recorder__dot {
		flex-shrink: 0;
		width: 9px;
		height: 9px;
		border-radius: 50%;
		background: rgba(255, 255, 255, 0.45);
	}
	.recorder__dot--recording {
		background: #ff5c8a;
		box-shadow: 0 0 0 3px rgba(255, 92, 138, 0.28);
	}
	.recorder__dot--error {
		background: #ffb020;
	}
	.recorder__btn {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 8px;
		width: 100%;
		height: 32px;
		margin-top: var(--s-3);
		border: 1px solid rgba(255, 255, 255, 0.25);
		border-radius: var(--r-3);
		background: transparent;
		color: var(--white);
		font-size: 13px;
		font-weight: 600;
	}
	.recorder__btn:hover {
		background: rgba(255, 255, 255, 0.1);
	}
</style>
