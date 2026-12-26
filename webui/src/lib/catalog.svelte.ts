import { api, type Catalog } from './api.js';

/** The projects and activities one can book on, also without a connection. */
class TheCatalog {
	#at = 0;
	list = $state.raw<Catalog>({ projects: [], activities: [] });

	/** Asks at most once a minute. */
	async load() {
		if (Date.now() - this.#at < 60_000 && this.list.projects.length) return;
		try {
			this.list = await api.catalog();
			this.#at = Date.now();
		} catch {
			// The clock says what is wrong with the connection.
		}
	}
}

export const theCatalog = new TheCatalog();
