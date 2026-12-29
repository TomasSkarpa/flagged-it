<script lang="ts">
	import { createEventDispatcher, onMount } from 'svelte';
	import { t } from '$lib/translations';
	import { locale } from '$lib/stores/locale';
	import { player } from '$lib/stores/player';
	import { ScoresError, suggestNicks, type Nick } from '$lib/api/scores';

	/** Change the name of an existing player instead of creating one. */
	export let rename = false;

	const dispatch = createEventDispatcher<{ done: void }>();

	let nicks: Nick[] = [];
	let busy = false;
	let error = '';

	$: L = $locale;

	async function load() {
		busy = true;
		error = '';
		try {
			nicks = await suggestNicks();
		} catch {
			error = 'score.error.network';
		} finally {
			busy = false;
		}
	}

	async function pick(name: string) {
		busy = true;
		error = '';
		try {
			await (rename ? player.rename(name) : player.create(name));
			dispatch('done');
		} catch (e) {
			error = e instanceof ScoresError && e.code === 'slow_down' ? 'score.error.slow_down' : 'score.error.network';
		} finally {
			busy = false;
		}
	}

	onMount(load);
</script>

<div data-testid="nickname-picker">
	<p class="font-semibold text-sandy-light mb-3">{t('score.nick.title', undefined, L)}</p>
	<div class="grid grid-cols-1 min-[360px]:grid-cols-2 gap-2 mb-3">
		{#each nicks as n (n.name)}
			<button
				type="button"
				class="flex items-center gap-2 min-w-0 px-2 sm:px-3 py-3 rounded-lg border-2 border-white/20 bg-white/10 text-sandy-light font-semibold text-left hover:border-accent transition-colors disabled:opacity-50"
				disabled={busy}
				on:click={() => pick(n.name)}
			>
				<span class="text-2xl leading-none" aria-hidden="true">{n.avatar}</span>
				<span class="min-w-0 leading-tight" dir="ltr">{n.name}</span>
			</button>
		{:else}
			{#if busy}
				{#each Array(6) as _}
					<div class="h-14 rounded-lg bg-white/10 animate-pulse"></div>
				{/each}
			{/if}
		{/each}
	</div>
	<button type="button" class="px-3 py-2 text-text-muted underline" disabled={busy} on:click={load}>
		🎲 {t('score.nick.more', undefined, L)}
	</button>
	{#if error}
		<p class="text-error font-semibold mt-2" role="alert">{t(error, undefined, L)}</p>
	{/if}
	{#if !rename}
		<p class="text-sm text-text-muted mt-2">🔒 {t('score.nick.privacy', undefined, L)}</p>
	{/if}
</div>
