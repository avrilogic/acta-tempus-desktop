import { api, type Recorder, type Status } from '#lib/api.js';

/** What the recorder does, for the sidebar and every page. */
class Live {
	status = $state<Status | null>(null);

	async refresh() {
		try {
			this.status = await api.status();
		} catch {
			// The next round asks again.
		}
	}

	async setPaused(paused: boolean) {
		this.show(await api.pause(paused));
	}

	show(recorder: Recorder) {
		if (this.status) this.status = { ...this.status, recorder };
	}
}

export const live = new Live();

export const modeText: Record<Recorder['mode'], string> = {
	recording: 'Nimmt auf',
	paused: 'Pausiert',
	idle: 'Niemand am Rechner',
	schedule: 'Außerhalb des Zeitplans',
	error: 'Aufnahme beendet'
};
