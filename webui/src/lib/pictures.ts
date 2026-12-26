import { api } from './api.js';

/** Enough for the pictures ahead while playing and the last ones behind. */
const most = 12;

/** Loaded and decoded pictures, so showing one is instant. */
export class Pictures {
	#ready = new Map<number, Promise<HTMLImageElement>>();

	get(id: number): Promise<HTMLImageElement> {
		let picture = this.#ready.get(id);
		this.#ready.delete(id); // to the end: the oldest use goes first
		if (!picture) {
			const img = new Image();
			img.draggable = false;
			img.src = api.image(id);
			picture = img.decode().then(() => img);
			picture.catch(() => this.#ready.delete(id));
		}
		this.#ready.set(id, picture);
		for (const old of this.#ready.keys()) {
			if (this.#ready.size <= most) break;
			this.#ready.delete(old);
		}
		return picture;
	}
}
