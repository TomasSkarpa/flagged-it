<script lang="ts">
	// Points for a finished game: saves them for a player, or offers a nickname.
	import { createEventDispatcher, onMount } from 'svelte';
	import { t } from '$lib/translations';
	import { locale } from '$lib/stores/locale';
	import { player } from '$lib/stores/player';
	import { ScoresError, suggestNicks, type ClaimResult, type FinishedGame, type Nick } from '$lib/api/scores';
	import { badgeIcon } from '$lib/utils/games';
	import NicknamePicker from './NicknamePicker.svelte';

	export let finished: FinishedGame;
	/** The nickname to offer; without it we make one up. */
	export let nick: Nick | null = null;
	/** The page shows the points itself, and may be opened again: nothing new, nothing shown. */
	export let quiet = false;

	const dispatch = createEventDispatcher<{ saved: void }>();

	let result: ClaimResult | null = null;
	let error = '';
	let picking = false;
	let busy = false;

	$: L = $locale;
	$: me = result?.player;

	$: hidden = quiet && (error ? !!messages[error] && error !== 'too_fast' : !result || !!result.alreadySaved);

	const messages: Record<string, string> = {
		daily_limit: 'score.error.daily_limit',
		claimed: 'score.error.claimed',
		no_game: 'score.error.no_game',
		too_fast: 'score.error.too_fast'
	};

	async function save() {
		error = '';
		try {
			result = await player.claim(finished);
			picking = false;
			if (result.saved) dispatch('saved');
			else if (!nick && result.points > 0) nick = (await suggestNicks())[0] ?? null;
		} catch (e) {
			const code = e instanceof ScoresError ? e.code : 'network';
			// The profile is gone from the server: ask for a new nickname.
			if (code === 'no_player') return save();
			error = code;
		}
	}

	// One tap: the offered nickname becomes the player.
	export async function saveAs(name: string) {
		if (picking || busy) return;
		busy = true;
		try {
			await player.create(name);
			await save();
		} catch {
			busy = false;
			picking = true; // somebody was faster: show other names
		} finally {
			busy = false;
		}
	}

	onMount(save);
</script>

{#if !hidden}
<div class="rounded-2xl border-2 border-warning/50 bg-warning/10 p-4 md:p-5 mb-8 text-center" data-testid="game-points" aria-live="polite">
	{#if error}
		<p class="text-sandy-light font-semibold">{t(messages[error] ?? 'score.error.network', undefined, L)}</p>
		{#if !messages[error] || error === 'too_fast'}
			<button type="button" class="btn-secondary px-6 py-2 mt-3" on:click={save}>{t('score.retry', undefined, L)}</button>
		{/if}
	{:else if !result}
		<div class="h-14 rounded-lg bg-white/10 animate-pulse"></div>
	{:else}
		{#if quiet}
			<!-- The points are above. -->
		{:else if result.points > 0}
			<p class="text-4xl font-bold text-sandy-light leading-tight" data-testid="points">
				⭐ <span dir="ltr">+{result.points}</span>
				<span class="text-xl font-semibold">{t('score.points', undefined, L)}</span>
			</p>
		{:else}
			<p class="text-lg font-semibold text-sandy-light" data-testid="points">{t('score.zero', undefined, L)}</p>
		{/if}
		{#if result.alreadySaved}
			<p class="text-text-muted">{t('score.error.claimed', undefined, L)}</p>
		{/if}
		{#if me}
			{#if result.newBest}
				<p class="font-semibold text-sandy-light mt-1">🎉 {t('score.new_best', undefined, L)}</p>
			{/if}
			{#if me.weekRank > 0}
				<p class="text-lg text-sandy-light mt-2">{t('score.rank_week', { Rank: me.weekRank }, L)}</p>
				{#if me.toNext > 0}
					<p class="text-text-muted">{t('score.to_next', { Points: me.toNext }, L)}</p>
				{/if}
			{/if}
			{#each result.newBadges ?? [] as id}
				<p class="mt-3 inline-flex items-center gap-2 px-4 py-2 mx-1 rounded-full bg-white/10 text-sandy-light font-semibold">
					<span class="text-2xl leading-none" aria-hidden="true">{badgeIcon(id)}</span>
					{t('score.new_badge', { Badge: t(`badge.${id}`, undefined, L) }, L)}
				</p>
			{/each}
			<p class="mt-3">
				<a href="/scoreboard" class="inline-block py-2 font-semibold text-accent underline">🏆 {t('score.open_board', undefined, L)}</a>
			</p>
		{:else if picking}
			<div class="mt-4 text-left"><NicknamePicker on:done={save} /></div>
		{:else if nick}
			<button type="button" class="btn-primary px-6 py-3 text-lg font-bold" disabled={busy} on:click={() => nick && saveAs(nick.name)} data-testid="save-as">
					<span aria-hidden="true">{nick.avatar}</span> {t('score.save_as', { Name: nick.name }, L)}
				</button>
				<button type="button" class="block mx-auto px-4 py-2 mt-1 text-text-muted underline" disabled={busy} on:click={() => (picking = true)}>
					🎲 {t('score.other_name', undefined, L)}
				</button>
		{/if}
	{/if}
</div>
{/if}
