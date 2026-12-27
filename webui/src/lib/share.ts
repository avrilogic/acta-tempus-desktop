import { toast } from 'svelte-sonner';
import { api, message, type Share } from './api.js';

/** Keeps what the person said about agents reading the day, and says what comes
 * next. Without an answer something went wrong. */
export async function decideShare(on: boolean): Promise<Share | null> {
	try {
		const share = await api.setShare(on);
		if (on) {
			toast.success('Dein Agent darf deinen Tag lesen', {
				description: 'In ActaTempus braucht er dafür das Recht „Vom Rechner lesen“ (Profil → Programme).'
			});
		} else toast.success('Agenten lesen deinen Tag nicht');
		return share;
	} catch (e) {
		toast.error(message(e));
		return null;
	}
}
