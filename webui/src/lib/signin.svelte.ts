import { toast } from 'svelte-sonner';
import { api, message, type SignIn } from './api.js';
import { theClock } from './clock.svelte.js';

/** Signing in to ActaTempus in the browser, the same on every page. */
class TheSignIn {
	state = $state.raw<SignIn>({ phase: 'idle', error: '', keyOnly: false, address: '' });
	/** The program is still finding out where to sign in. */
	busy = $state(false);
	/** Counts up with every sign-in that worked. */
	worked = $state(0);
	#timer: ReturnType<typeof setTimeout> | undefined;

	/** Looks how far it is, and goes on looking while the browser is at work. */
	async refresh() {
		clearTimeout(this.#timer);
		try {
			await this.#show(await api.signInState());
		} catch {
			// The next round asks again.
		}
		if (this.state.phase === 'waiting') {
			clearTimeout(this.#timer);
			this.#timer = setTimeout(() => this.refresh(), 1000);
		}
	}

	/** Opens the browser. Without an address it is the one of the settings. */
	start(url = '') {
		return this.#run(() => api.signIn(url));
	}
	reopen() {
		return this.#run(api.reopenSignIn);
	}
	cancel() {
		return this.#run(api.cancelSignIn);
	}

	async #run(work: () => Promise<SignIn>) {
		if (this.busy) return;
		this.busy = true;
		try {
			await this.#show(await work());
		} catch (e) {
			toast.error(message(e));
		}
		this.busy = false;
		this.refresh();
	}

	async #show(next: SignIn) {
		const over = this.state.phase === 'waiting' && next.phase === 'done';
		this.state = next;
		if (!over) return;
		this.worked++;
		toast.success('Mit ActaTempus verbunden');
		await theClock.refresh();
	}
}

export const theSignIn = new TheSignIn();
