<script lang="ts">
	import ScoreDisplay from '$lib/components/ui/ScoreDisplay.svelte';
	import ProgressBar from '$lib/components/ui/ProgressBar.svelte';
	import ScoreChase from '$lib/components/score/ScoreChase.svelte';
	import type { GameId } from '$lib/api/scores';
	import { t } from '$lib/translations';
	import { locale } from '$lib/stores/locale';

	export let score: number;
	export let total: number;
	export let currentRound: number;
	export let totalRounds: number;
	export let showProgressBar: boolean = true;
	/** When set (e.g. flag color points / max points), ScoreDisplay uses this as the denominator instead of round count. */
	export let scoreDenominator: number | null = null;
	/** Shows points, combo and a score to beat. */
	export let game: GameId | null = null;
	export let points = 0;
	export let run = 0;
	
	// Reactive translations - will update when locale changes
	$: currentLocale = $locale;
	$: roundText = t('game.round.progress', [currentRound, totalRounds], currentLocale);
	$: scoreDisplayTotal = scoreDenominator ?? total;
</script>

<div class="mb-2">
	<div class="flex flex-row items-center justify-between gap-2 mb-2">
		<div class="text-base text-text-light font-semibold stat-number round-counter">
			{roundText}
		</div>
		{#if !game}
			<ScoreDisplay {score} total={scoreDisplayTotal} showPercentage={false} showProgress={false} />
		{/if}
	</div>
	{#if showProgressBar}
		<ProgressBar current={total} total={totalRounds} showLabel={false} />
	{/if}
	{#if game}
		<ScoreChase {game} {points} {run} />
	{/if}
</div>

<style>
	/* Light mode: round counter text should be dark */
	:global(:root.light) .round-counter {
		color: #0F172A !important;
	}
</style>
