<!-- Why nothing reaches ActaTempus from here, and the way out of it. -->
<script lang="ts">
	import SignIn from '#lib/components/SignIn.svelte';

	/** Signed in once, but not any more. */
	let { expired }: { expired: boolean } = $props();
</script>

<div class="alert notice">
	<SignIn
		wide
		why={expired
			? 'Deine Anmeldung bei ActaTempus gilt nicht mehr. Uhr und Buchungen gehen trotzdem, sie werden übertragen, sobald du wieder angemeldet bist.'
			: 'Zum Buchen fehlt noch die Verbindung zu ActaTempus.'}
	/>
</div>
