/** Zoom and pan of a picture in a box. A view does not know the size of the
 * box, so it survives a change of the window and the next picture. */

export type Size = { w: number; h: number };
/** zoom 1 shows the whole picture; x and y are the point of the picture in the
 * middle of the box, 0 to 1. */
export type View = { zoom: number; x: number; y: number };

export const whole: View = { zoom: 1, x: 0.5, y: 0.5 };

/** Screen pixels per picture pixel at zoom 1. */
export const fit = (box: Size, image: Size) => Math.min(box.w / image.w, box.h / image.h);

/** No closer than 8 screen pixels per picture pixel, but always a bit. */
const closest = (box: Size, image: Size) => Math.max(4, 8 / fit(box, image));

/** Zoom within its bounds, and no empty space beside a picture that fills the
 * box. */
export function clamp(view: View, box: Size, image: Size): View {
	const zoom = Math.min(closest(box, image), Math.max(1, view.zoom));
	const scale = fit(box, image) * zoom;
	const middle = (at: number, room: number, size: number) => {
		const half = room / 2 / (size * scale);
		return half >= 0.5 ? 0.5 : Math.min(1 - half, Math.max(half, at));
	};
	return { zoom, x: middle(view.x, box.w, image.w), y: middle(view.y, box.h, image.h) };
}

/** Zooms by a factor; what is at (px, py) in the box stays there. */
export function zoomAt(view: View, factor: number, px: number, py: number, box: Size, image: Size): View {
	const from = clamp(view, box, image);
	const zoom = Math.min(closest(box, image), Math.max(1, from.zoom * factor));
	const shift = (1 / from.zoom - 1 / zoom) / fit(box, image);
	return clamp(
		{
			zoom,
			x: from.x + ((px - box.w / 2) * shift) / image.w,
			y: from.y + ((py - box.h / 2) * shift) / image.h
		},
		box,
		image
	);
}

/** Moves the picture by screen pixels. */
export function pan(view: View, dx: number, dy: number, box: Size, image: Size): View {
	const scale = fit(box, image) * view.zoom;
	return clamp(
		{ zoom: view.zoom, x: view.x - dx / (image.w * scale), y: view.y - dy / (image.h * scale) },
		box,
		image
	);
}

export type Rect = { x: number; y: number; w: number; h: number };

/** Where the picture lies in the box, in screen pixels. */
export function place(view: View, box: Size, image: Size): Rect {
	const { zoom, x, y } = clamp(view, box, image);
	const scale = fit(box, image) * zoom;
	const [w, h] = [image.w * scale, image.h * scale];
	return { x: box.w / 2 - x * w, y: box.h / 2 - y * h, w, h };
}

/** The part of the picture that shows, in its own pixels; null when all of it
 * does. */
export function visible(view: View, box: Size, image: Size): Rect | null {
	const at = place(view, box, image);
	const scale = at.w / image.w;
	const side = (start: number, room: number, size: number) => {
		const from = Math.max(0, Math.round(-start / scale));
		return [from, Math.min(size, Math.round((room - start) / scale)) - from] as const;
	};
	const [x, w] = side(at.x, box.w, image.w);
	const [y, h] = side(at.y, box.h, image.h);
	return w >= image.w && h >= image.h ? null : { x, y, w, h };
}
