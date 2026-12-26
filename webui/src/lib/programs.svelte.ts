import { api, type Program } from './api.js';

/** Name, color and icon of the recorded programs. */
class Programs {
	#list = $state.raw<Program[]>([]);
	#byProcess = $derived(new Map(this.#list.map((p) => [p.process.toLowerCase(), p])));
	#byName = $derived.by(() => {
		const out = new Map<string, Program>();
		// Of two exes with one name the one with an icon counts.
		for (const p of this.#list) if (!out.get(p.name)?.icon) out.set(p.name, p);
		return out;
	});

	async load() {
		try {
			this.#list = await api.programs();
		} catch {
			// Everything works without colors too; the page says what is wrong.
		}
	}

	name(process: string): string {
		const known = this.#byProcess.get(process.toLowerCase());
		return known?.name ?? (process.replace(/\.exe$/i, '') || 'Unbekannt');
	}

	/** Whether the program has a color of its own. */
	colored = (name: string) => !!this.#byName.get(name)?.color;
	color = (name: string) => `var(--program-${this.#byName.get(name)?.color ?? 0})`;

	icon(name: string): string | undefined {
		const p = this.#byName.get(name);
		return p?.icon ? api.icon(p.process) : undefined;
	}
}

export const programs = new Programs();
