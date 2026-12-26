import { describe, expect, it } from 'vitest';
import { pan, place, visible, whole, zoomAt } from './zoom.js';

const box = { w: 1000, h: 500 };
const image = { w: 4000, h: 1000 }; // fits at a quarter, with space above and below

/** The point of the picture under a point of the box, in its own pixels. */
function under(view: typeof whole, px: number, py: number) {
	const at = place(view, box, image);
	return [((px - at.x) / at.w) * image.w, ((py - at.y) / at.h) * image.h].map(Math.round);
}

describe('zoom', () => {
	it('shows the whole picture in the middle', () => {
		expect(place(whole, box, image)).toEqual({ x: 0, y: 125, w: 1000, h: 250 });
		expect(visible(whole, box, image)).toBeNull();
	});
	it('keeps the point under the mouse', () => {
		const near = zoomAt(whole, 4, 300, 250, box, image);
		expect(under(near, 300, 250)).toEqual(under(whole, 300, 250));
		const back = zoomAt(near, 0.5, 300, 250, box, image);
		expect(under(back, 300, 250)).toEqual(under(whole, 300, 250));
	});
	it('goes back to the whole picture and no further', () => {
		expect(zoomAt(zoomAt(whole, 6, 990, 130, box, image), 0.01, 10, 10, box, image)).toEqual(whole);
	});
	it('stops at the edges', () => {
		const near = zoomAt(whole, 4, 500, 250, box, image);
		expect(place(pan(near, 99999, 99999, box, image), box, image)).toMatchObject({ x: 0, y: 0 });
		expect(visible(pan(near, -99999, 0, box, image), box, image)).toEqual({ x: 3000, y: 250, w: 1000, h: 500 });
	});
});
