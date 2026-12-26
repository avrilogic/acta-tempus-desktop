<!-- A picture that uses all the room there is. The wheel zooms at the mouse,
     dragging moves it, a double click goes in and out. -->
<script lang="ts">
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import { MinusSignIcon, PlusSignIcon } from '@hugeicons/core-free-icons';
	import { fit, pan, place, visible, whole, zoomAt } from '#lib/zoom.js';

	let { picture, label }: { picture: HTMLImageElement | null; label: string } = $props();

	let view = $state.raw(whole);
	let dragging = $state(false);
	let last = { x: 0, y: 0 };
	let [w, h] = $state([0, 0]);

	const box = $derived({ w, h });
	const image = $derived(picture && { w: picture.naturalWidth, h: picture.naturalHeight });
	const at = $derived(image && w && h ? place(view, box, image) : null);

	/** Zooms in the middle. */
	export function zoomBy(factor: number) {
		if (image) view = zoomAt(view, factor, w / 2, h / 2, box, image);
	}
	export function reset() {
		view = whole;
	}
	/** What shows, in pixels of the picture; null for all of it. */
	export const cut = () => (image ? visible(view, box, image) : null);

	function wheel(e: WheelEvent) {
		e.preventDefault();
		if (!image) return;
		const lines = e.deltaMode === WheelEvent.DOM_DELTA_LINE ? 33 : 1;
		view = zoomAt(view, Math.exp(-e.deltaY * lines * 0.002), e.offsetX, e.offsetY, box, image);
	}

	function down(e: PointerEvent & { currentTarget: HTMLElement }) {
		if (e.button !== 0 || view.zoom === 1) return;
		e.currentTarget.setPointerCapture(e.pointerId);
		dragging = true;
		last = { x: e.clientX, y: e.clientY };
	}

	function move(e: PointerEvent) {
		if (!dragging || !image) return;
		view = pan(view, e.clientX - last.x, e.clientY - last.y, box, image);
		last = { x: e.clientX, y: e.clientY };
	}

	function toggle(e: MouseEvent) {
		if (!image) return;
		const real = 1 / fit(box, image); // one picture pixel on one of the screen
		view = view.zoom > 1 ? whole : zoomAt(view, Math.max(2, real), e.offsetX, e.offsetY, box, image);
	}
</script>

<div class="zoom">
	<div
		class={['zoom__area', { near: view.zoom > 1, dragging }]}
		role="img"
		aria-label={label}
		bind:clientWidth={w}
		bind:clientHeight={h}
		onwheel={wheel}
		onpointerdown={down}
		onpointermove={move}
		onpointerup={() => (dragging = false)}
		onpointercancel={() => (dragging = false)}
		ondblclick={toggle}
	>
		{#if picture && at}
			<div
				class="zoom__picture"
				style="width:{at.w}px;height:{at.h}px;transform:translate({at.x}px,{at.y}px)"
				{@attach (node) => node.replaceChildren(picture)}
			></div>
		{/if}
	</div>
	<div class="zoom__buttons">
		<button type="button" aria-label="Kleiner" title="Kleiner (−)" disabled={view.zoom <= 1} onclick={() => zoomBy(1 / 1.5)}>
			<HugeiconsIcon icon={MinusSignIcon} size={14} strokeWidth={2} />
		</button>
		<button type="button" class="num" title="Ganz zeigen (0)" onclick={reset}>{Math.round(view.zoom * 100)} %</button>
		<button type="button" aria-label="Größer" title="Größer (+)" onclick={() => zoomBy(1.5)}>
			<HugeiconsIcon icon={PlusSignIcon} size={14} strokeWidth={2} />
		</button>
	</div>
</div>

<style>
	.zoom {
		position: relative;
		border-radius: var(--r-3);
		background: #10161f;
		overflow: hidden;
	}
	.zoom__area {
		position: absolute;
		inset: 0;
		touch-action: none;
		user-select: none;
	}
	.near {
		cursor: grab;
	}
	.dragging {
		cursor: grabbing;
	}
	/* The mouse belongs to the area, so its offsets are those of the box. */
	.zoom__picture {
		position: absolute;
		top: 0;
		left: 0;
		transform-origin: 0 0;
		pointer-events: none;
	}
	.zoom__picture :global(img) {
		display: block;
		width: 100%;
		max-width: none;
		height: 100%;
	}
	.zoom__buttons {
		position: absolute;
		right: 12px;
		bottom: 12px;
		display: flex;
		border-radius: var(--r-3);
		background: rgba(16, 22, 31, 0.78);
		box-shadow: 0 0 0 1px rgba(255, 255, 255, 0.18);
		color: var(--white);
		overflow: hidden;
	}
	.zoom__buttons button {
		display: flex;
		align-items: center;
		justify-content: center;
		min-width: 34px;
		height: 30px;
		border: none;
		background: none;
		color: inherit;
		font-size: 12px;
	}
	.zoom__buttons .num {
		min-width: 62px;
	}
	.zoom__buttons button:hover:not(:disabled) {
		background: rgba(255, 255, 255, 0.16);
	}
	.zoom__buttons button:disabled {
		opacity: 0.4;
	}
</style>
