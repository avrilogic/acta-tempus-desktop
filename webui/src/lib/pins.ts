import { toast } from 'svelte-sonner';
import { api, message, type Pin } from './api.js';

/** Kept pictures of a time that are not in ActaTempus yet. */
export const waiting = (pins: Pin[], span: { start: number; end: number }) =>
	pins.filter((p) => !p.entryId && p.at >= span.start && p.at < span.end);

/** Puts pictures to an entry. The entry stands whatever becomes of them: what
 * does not arrive stays kept and can be sent again. */
export async function upload(pins: Pin[], entryId: string) {
	for (const [i, pin] of pins.entries()) {
		try {
			await api.uploadPin(pin.id, entryId);
		} catch (e) {
			const rest = pins.length - i;
			toast.error(rest === 1 ? 'Ein Bild fehlt noch in ActaTempus' : `${rest} Bilder fehlen noch in ActaTempus`, {
				description: message(e)
			});
			return;
		}
	}
}
