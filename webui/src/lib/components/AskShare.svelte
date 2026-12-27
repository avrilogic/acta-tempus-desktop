<!-- The question whether agents may read the day. It comes once for each
	connection: whoever does not know the switch would wonder why their agent sees
	nothing. -->
<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';

	let { onanswer }: { onanswer: (on: boolean) => Promise<void> } = $props();

	let busy = $state(false);

	async function answer(on: boolean) {
		busy = true;
		await onanswer(on);
		busy = false;
	}
</script>

<div class="ask">
	<div>
		<h3>Darf dein Agent deinen Tag lesen?</h3>
		<p>
			Claude, ChatGPT oder ein anderer Agent, den du mit ActaTempus verbunden hast, sieht dort nur, was gebucht ist.
			Mit deinem Ja sieht er auf Nachfrage auch, woran du an diesem Rechner gesessen hast, und findet, was noch
			fehlt: Zeiten, Programme und Fenstertitel, keine Bilder und nichts, was du als privat markiert hast.
		</p>
		<p>Deine Buchungen werden so oder so übertragen. Ändern kannst du das jederzeit in den Einstellungen.</p>
	</div>
	<div class="buttons">
		<Button variant="outline" disabled={busy} onclick={() => answer(false)}>Nein, nicht erlauben</Button>
		<Button disabled={busy} onclick={() => answer(true)}>Ja, erlauben</Button>
	</div>
</div>

<style>
	.ask {
		display: flex;
		flex-direction: column;
		gap: var(--s-4);
	}
	h3 {
		margin: 0;
		font-size: 15px;
		font-weight: 700;
	}
	p {
		margin: var(--s-2) 0 0;
		max-width: 76ch;
		font-size: 13px;
		line-height: 1.5;
		color: var(--slate);
	}
	.buttons {
		display: flex;
		flex-wrap: wrap;
		gap: var(--s-2);
	}
</style>
