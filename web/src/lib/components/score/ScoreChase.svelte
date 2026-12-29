<script lang="ts">
	// Points while you play: what this game is worth, the combo, and a score to beat.
	import { onDestroy, onMount } from 'svelte';
	import { fly } from 'svelte/transition';
	import { t } from '$lib/translations';
	import { locale } from '$lib/stores/locale';
	import { player } from '$lib/stores/player';
	import { fetchTargets, type GameId, type Target } from '$lib/api/scores';

	export let game: GameId;
	export let points: number;
	/** Right answers in a row, in games with combos. */
	export let run = 0;

	const COMBO_FROM = 3;
	const POINTS_COMBO = 5;

	let targets: Target[] = [];
	let passed: Target | null = null; // the last one left behind
	let celebrate = false;
	let timer: ReturnType<typeof setTimeout>;
	let before = points;
	let gained = 0;
	let pop = 0;

	$: L = $locale;
	$: if (points !== before) {
		gained = points - before;
		before = points;
		if (gained > 0) pop++;
		overtake();
	}
	$: next = targets.find((x) => x.points >= points);
	$: party = passed && (celebrate || !next) ? passed : null;
	$: from = passed?.points ?? 0;
	$: progress = next ? Math.min(100, ((points - from) / Math.max(1, next.points - from)) * 100) : 0;

	/** Everybody with fewer points is behind; say it about the best of them for a moment. */
	function overtake() {
		const behind = targets.filter((x) => x.points < points).pop() ?? null;
		if (behind && behind !== passed) {
			celebrate = true;
			clearTimeout(timer);
			timer = setTimeout(() => (celebrate = false), 2500);
		}
		passed = behind;
	}

	onMount(async () => {
		try {
			targets = await fetchTargets($player?.token ?? '', game);
		} catch {
			// The game is fine without somebody to beat.
		}
	});
	onDestroy(() => clearTimeout(timer));
</script>

<div class="flex items-center gap-x-4 gap-y-2 flex-wrap mt-3 min-h-[2rem]" data-testid="chase">
	<span class="relative font-bold text-xl text-sandy-light stat-number whitespace-nowrap">
		<span aria-hidden="true">⭐</span>
		{points}
		<span class="sr-only">{t('score.points', undefined, L)}</span>
		{#key pop}
			{#if pop > 0}
				<span class="gain" dir="ltr" aria-hidden="true">+{run >= COMBO_FROM ? `${gained - POINTS_COMBO} 🔥+${POINTS_COMBO}` : gained}</span>
			{/if}
		{/key}
	</span>
	{#if run >= 2}
		<span class="px-3 py-0.5 rounded-full bg-warning/20 border border-warning/60 font-bold text-sandy-light whitespace-nowrap" in:fly={{ y: 8, duration: 200 }} data-testid="combo">
			🔥 {t('combo.label', { Count: run }, L)}
		</span>
	{/if}
	{#if targets.length}
		<!-- On phones this has a line of its own, so nothing moves when a combo comes or goes. -->
		<span class="basis-full sm:basis-0 sm:grow min-w-0 min-h-[1.5rem] flex items-center gap-2 text-sm md:text-base" data-testid="target">
			{#if party}
				<span class="font-bold text-success truncate" in:fly={{ y: 8, duration: 200 }}>
					🎉 {t(party.kind === 'self' ? 'target.self_passed' : 'target.passed', { Name: party.name }, L)}
				</span>
			{:else if next}
				<span class="text-sandy-light font-semibold truncate" aria-hidden="true">
					{next.avatar} {next.kind === 'self' ? t('home.game.best', { Points: next.points }, L) : next.name}
				</span>
				<span class="flex-1 min-w-[3rem] max-w-[14rem] h-2 rounded-full bg-white/10 border border-white/20 overflow-hidden" aria-hidden="true">
					<span class="block h-full rounded-full bg-warning transition-all duration-500" style="width: {progress}%"></span>
				</span>
				{#if next.kind !== 'self'}<span class="font-bold text-sandy-light stat-number" aria-hidden="true">{next.points}</span>{/if}
				<span class="sr-only">
					{t(next.kind === 'self' ? 'target.self' : 'target.to_go', { Name: next.name, Points: next.points, ToGo: next.points - points }, L)}
				</span>
			{/if}
		</span>
	{/if}
</div>

<style>
	.gain {
		position: absolute;
		inset-inline-start: 1.75rem;
		bottom: 90%;
		z-index: 10;
		font-size: 1rem;
		color: var(--color-success);
		white-space: nowrap;
		pointer-events: none;
		animation: gain 1.2s ease-out forwards;
	}
	@keyframes gain {
		0% { opacity: 0; transform: translateY(0.5rem); }
		20% { opacity: 1; }
		100% { opacity: 0; transform: translateY(-0.75rem); }
	}
	@media (prefers-reduced-motion: reduce) {
		.gain { animation: none; opacity: 0; }
	}
</style>
