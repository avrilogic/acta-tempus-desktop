import { toast } from 'svelte-sonner';
import { api, message, type ClockState } from './api.js';

/** The clock of ActaTempus, the same on every page. */
class TheClock {
	state = $state.raw<ClockState | null>(null);
	/** Goes on every second, for what runs. */
	now = $state(Date.now());
	/** Counts up whenever something was booked, started or stopped: the pages
	 * then look again. */
	changes = $state(0);
	busy = $state(false);

	/** Milliseconds of the running timer, without its pauses. */
	elapsed = $derived.by(() => {
		const timer = this.state?.timer;
		if (!timer) return 0;
		return timer.paused ? timer.elapsedMs : Math.max(0, this.now - timer.from);
	});
	/** Presence of today by the Stempeluhr. */
	present = $derived.by(() => {
		const clock = this.state?.clock;
		if (!clock) return 0;
		return clock.doneMs + (clock.in ? Math.max(0, this.now - clock.since) : 0);
	});
	problems = $derived(this.state?.waiting.filter((op) => op.problem) ?? []);

	show(next: ClockState) {
		if (this.state && signature(this.state) !== signature(next)) this.changes++;
		this.state = next;
		this.now = Date.now();
	}

	async refresh() {
		try {
			this.show(await api.clock());
		} catch {
			// The next round asks again.
		}
	}

	/** Does something with the clock. It says itself why it did not work. */
	async run(work: () => Promise<ClockState>): Promise<boolean> {
		if (this.busy) return false;
		this.busy = true;
		try {
			this.show(await work());
			return true;
		} catch (e) {
			toast.error(message(e));
			return false;
		} finally {
			this.busy = false;
		}
	}
}

/** What the lists of entries depend on. */
const signature = (s: ClockState) =>
	JSON.stringify([s.connected, s.online, s.timer?.projectId, s.timer?.start, s.timer?.description, s.bookedMs, s.lastEnd, s.waiting]);

export const theClock = new TheClock();
