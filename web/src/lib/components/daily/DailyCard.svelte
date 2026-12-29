<script lang="ts">
	// The daily challenge on the home page: play, or see how it went.
	import { onMount } from 'svelte';
	import { t } from '$lib/translations';
	import { locale } from '$lib/stores/locale';
	import { player } from '$lib/stores/player';
	import { fetchDaily, loadDailySeat, type Daily } from '$lib/api/daily';
	import DailyMarks from './DailyMarks.svelte';

	let daily: Daily | null = null;

	$: L = $locale;
	$: you = daily?.result.you;

	onMount(async () => {
		try {
			daily = await fetchDaily($player?.token ?? '', loadDailySeat());
		} catch {
			// Offline: the card still leads to the challenge.
		}
	});
</script>

<a
	href="/daily"
	class="card-game !p-5 md:!p-6 mb-4 flex flex-wrap items-center gap-4 no-underline transition-all duration-300 hover:shadow-glow !border-warning"
	data-testid="home-daily"
>
	<span class="text-5xl leading-none" aria-hidden="true">⚡</span>
	<span class="flex-1 min-w-[11rem]">
		<strong class="block text-2xl text-sandy-light leading-tight">{t('daily.title', undefined, L)}</strong>
		{#if you}
			<span class="flex flex-wrap items-center gap-x-3 gap-y-1 mt-1 text-text-muted">
				<DailyMarks marks={you.marks} />
				{(daily?.result.players ?? 0) > 1
					? t('daily.rank', { Rank: you.rank, Players: daily?.result.players ?? 0 }, L)
					: t('daily.first', undefined, L)}
			</span>
		{:else}
			<span class="text-text-muted">{t('daily.description', undefined, L)}</span>
		{/if}
	</span>
	<span class="{you ? 'btn-secondary' : 'btn-primary'} px-8 py-3 text-lg font-bold w-full sm:w-auto text-center">
		{t(you ? 'daily.results' : daily?.result.started ? 'daily.continue' : 'daily.start', undefined, L)}
	</span>
</a>
